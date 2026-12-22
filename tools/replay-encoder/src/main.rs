use std::env;
use std::fs::{self, File};
use std::io::BufWriter;

use base64::Engine;
use image::DynamicImage;
use oxideav_aac::{
    asc_writer,
    encoder::{EncoderConfig as AacEncoderConfig, StreamEncoder},
};
use oxideav_core::{
    CodecId, Frame, Packet, PixelFormat, Rational, StreamInfo, TimeBase, VideoFrame, VideoPlane,
};
use oxideav_mp4::{muxer, Mp4MuxerOptions};
use serde::Deserialize;

#[derive(Deserialize)]
struct Job {
    output: String,
    width: u32,
    height: u32,
    fps: u32,
    audio_sample_rate: u32,
    audio_channels: u16,
    frames: Vec<FrameInput>,
}

#[derive(Deserialize)]
struct FrameInput {
    png_base64: String,
    pcm_s16le_base64: String,
    duration_frames: u32,
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let input = fs::read_to_string(env::args().nth(1).ok_or("missing job path")?)?;
    let job: Job = serde_json::from_str(&input)?;
    encode(job)
}

fn encode(job: Job) -> Result<(), Box<dyn std::error::Error>> {
    if job.width == 0 || job.height == 0 || job.fps == 0 {
        return Err("invalid video dimensions or frame rate".into());
    }
    let time_base = TimeBase::new(1, job.fps as i64);
    let mut h264_params = oxideav_core::CodecParameters::video(CodecId::new("h264"));
    h264_params.width = Some(job.width);
    h264_params.height = Some(job.height);
    h264_params.pixel_format = Some(PixelFormat::Yuv420P);
    h264_params.frame_rate = Some(Rational::new(job.fps as i64, 1));
    // Replays are slideshows: every scene is encoded once as a keyframe and held for its duration.
    h264_params.options.insert("gop", "1");
    h264_params.options.insert("qp", "28");

    let mut video_encoder = oxideav_h264::h264_encoder::make_encoder(&h264_params)?;

    let t0 = std::time::Instant::now();
    let mut video_packets = Vec::new();
    let mut scene_starts = Vec::new();
    let mut audio_packets = Vec::new();
    let mut audio_pcm = Vec::new();
    let mut pts = 0i64;
    for (index, frame_input) in job.frames.iter().enumerate() {
        if frame_input.duration_frames == 0 {
            continue;
        }
        let png = base64::engine::general_purpose::STANDARD.decode(&frame_input.png_base64)?;
        let image = image::load_from_memory(&png)?;
        let frame = Frame::Video(VideoFrame {
            pts: Some(index as i64),
            planes: to_yuv420(&image, job.width, job.height),
        });
        video_encoder.send_frame(&frame)?;
        while let Ok(packet) = video_encoder.receive_packet() {
            video_packets.push(packet);
        }
        scene_starts.push((pts, frame_input.duration_frames as i64));
        pts += frame_input.duration_frames as i64;
        let pcm =
            base64::engine::general_purpose::STANDARD.decode(&frame_input.pcm_s16le_base64)?;
        audio_pcm.extend_from_slice(&pcm);
    }
    eprintln!("T video {:?}", t0.elapsed());
    video_encoder.flush()?;
    while let Ok(packet) = video_encoder.receive_packet() {
        video_packets.push(packet);
    }
    if video_packets.len() != scene_starts.len() {
        return Err(format!(
            "H.264 encoder produced {} packets for {} scenes",
            video_packets.len(),
            scene_starts.len()
        )
        .into());
    }
    let hop_bytes = 1024usize * job.audio_channels as usize * 2;
    let hops: Vec<Vec<u8>> = audio_pcm
        .chunks(hop_bytes)
        .map(|chunk| {
            let mut hop = chunk.to_vec();
            hop.resize(hop_bytes, 0);
            hop
        })
        .collect();
    // The AAC rate loop is slow, so independent segments are encoded in parallel. Each segment
    // is primed with the preceding hops so the transform overlap stays continuous.
    const SEGMENT_HOPS: usize = 128;
    const PRIME_HOPS: usize = 2;
    let segment_starts: Vec<usize> = (0..hops.len()).step_by(SEGMENT_HOPS).collect();
    let workers = std::thread::available_parallelism().map_or(2, |n| n.get());
    let next_segment = std::sync::atomic::AtomicUsize::new(0);
    let results = std::sync::Mutex::new(vec![None; segment_starts.len()]);
    let failure = std::sync::Mutex::new(None::<String>);
    std::thread::scope(|scope| {
        for _ in 0..workers.min(segment_starts.len()) {
            scope.spawn(|| loop {
                let slot = next_segment.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
                if slot >= segment_starts.len() {
                    return;
                }
                let start = segment_starts[slot];
                let end = (start + SEGMENT_HOPS).min(hops.len());
                let prime_from = start.saturating_sub(PRIME_HOPS);
                let is_last = end == hops.len();
                match encode_audio_segment(
                    &job,
                    &hops[prime_from..end],
                    start - prime_from,
                    is_last,
                ) {
                    Ok(packets) => results.lock().unwrap()[slot] = Some(packets),
                    Err(error) => {
                        *failure.lock().unwrap() = Some(error);
                        return;
                    }
                }
            });
        }
    });
    if let Some(error) = failure.into_inner().unwrap() {
        return Err(error.into());
    }
    for segment in results.into_inner().unwrap() {
        audio_packets.extend(segment.ok_or("audio segment missing")?);
    }
    eprintln!("T audio {:?}", t0.elapsed());

    let first_video = video_packets
        .first()
        .ok_or("H.264 encoder produced no packets")?;
    let avcc = avcc_from_annex_b(&first_video.data)?;
    let mut video_params = h264_params;
    video_params.extradata = avcc;
    let mut audio_params = oxideav_core::CodecParameters::audio(CodecId::new("aac"));
    audio_params.sample_rate = Some(job.audio_sample_rate);
    audio_params.channels = Some(job.audio_channels);
    audio_params.extradata = asc_writer::aac_lc_asc(
        job.audio_sample_rate,
        channel_configuration(job.audio_channels),
    );
    audio_params.bit_rate = Some(192_000);

    let streams = vec![
        StreamInfo {
            index: 0,
            time_base,
            duration: None,
            start_time: Some(0),
            params: video_params,
        },
        StreamInfo {
            index: 1,
            time_base: TimeBase::new(1, job.audio_sample_rate as i64),
            duration: None,
            start_time: Some(0),
            params: audio_params,
        },
    ];
    let output = BufWriter::new(File::create(&job.output)?);
    let mut muxer = muxer::open_with_options(
        Box::new(output),
        &streams,
        Mp4MuxerOptions {
            faststart: true,
            ..Mp4MuxerOptions::default()
        },
    )?;
    muxer.write_header()?;
    for (packet, (start, length)) in video_packets.into_iter().zip(scene_starts) {
        let data = annex_b_to_avcc(&packet.data)?;
        let packet = Packet { data, ..packet }
            .with_pts(start)
            .with_dts(start)
            .with_duration(length);
        muxer.write_packet(&packet)?;
    }
    let mut audio_pts = 0i64;
    for adts in audio_packets {
        let (payload, samples) = strip_adts(&adts)?;
        let packet = Packet::new(1, TimeBase::new(1, job.audio_sample_rate as i64), payload)
            .with_pts(audio_pts)
            .with_dts(audio_pts)
            .with_duration(samples as i64);
        muxer.write_packet(&packet)?;
        audio_pts += samples as i64;
    }
    muxer.write_trailer()?;
    Ok(())
}

fn encode_audio_segment(
    job: &Job,
    hops: &[Vec<u8>],
    skip: usize,
    finish: bool,
) -> Result<Vec<Vec<u8>>, String> {
    let mut encoder = StreamEncoder::new(AacEncoderConfig {
        sample_rate: job.audio_sample_rate,
        channels: job.audio_channels as u8,
        bitrate: 192_000,
    })
    .map_err(|error| error.to_string())?;
    encoder.set_tns(false);
    encoder.set_pns(false);
    let mut packets = Vec::with_capacity(hops.len());
    let mut silent_run = 0usize;
    let mut silent_frame: Option<Vec<u8>> = None;
    for (index, hop) in hops.iter().enumerate() {
        silent_run = if hop.iter().all(|byte| *byte == 0) {
            silent_run + 1
        } else {
            0
        };
        // Settled silence encodes identically, so it reuses one frame.
        let reuse = index >= skip && silent_run > 2;
        let adts = match (&silent_frame, reuse) {
            (Some(frame), true) => frame.clone(),
            _ => {
                let adts = encoder
                    .encode_frame(&bytes_to_i16(hop))
                    .map_err(|error| error.to_string())?;
                if silent_run > 2 {
                    silent_frame = Some(adts.clone());
                }
                adts
            }
        };
        if index >= skip {
            packets.push(adts);
        }
    }
    if finish {
        packets.push(encoder.finish().map_err(|error| error.to_string())?);
    }
    Ok(packets)
}

fn channel_configuration(channels: u16) -> u8 {
    match channels {
        1 => 1,
        2 => 2,
        3 => 3,
        4 => 4,
        5 => 5,
        6 => 6,
        8 => 7,
        _ => 2,
    }
}

fn strip_adts(frame: &[u8]) -> Result<(Vec<u8>, usize), Box<dyn std::error::Error>> {
    let (header, offset) = oxideav_aac::adts::AdtsHeader::parse(frame)?;
    let end = header.aac_frame_length as usize;
    if end > frame.len() {
        return Err("truncated ADTS frame".into());
    }
    Ok((frame[offset..end].to_vec(), 1024))
}

fn split_annex_b(data: &[u8]) -> Vec<&[u8]> {
    let mut units = Vec::new();
    let mut starts = Vec::new();
    let mut index = 0;
    while index + 3 < data.len() {
        let length = if data[index..].starts_with(&[0, 0, 0, 1]) {
            4
        } else if data[index..].starts_with(&[0, 0, 1]) {
            3
        } else {
            index += 1;
            continue;
        };
        starts.push((index, length));
        index += length;
    }
    for (n, (start, prefix)) in starts.iter().enumerate() {
        let end = starts
            .get(n + 1)
            .map(|(next, _)| *next)
            .unwrap_or(data.len());
        let unit = &data[start + prefix..end];
        if !unit.is_empty() {
            units.push(unit);
        }
    }
    units
}

fn avcc_from_annex_b(data: &[u8]) -> Result<Vec<u8>, Box<dyn std::error::Error>> {
    let units = split_annex_b(data);
    let sps = units
        .iter()
        .find(|unit| unit[0] & 0x1f == 7)
        .ok_or("H.264 SPS missing")?;
    let pps = units
        .iter()
        .find(|unit| unit[0] & 0x1f == 8)
        .ok_or("H.264 PPS missing")?;
    if sps.len() < 4 {
        return Err("H.264 SPS is truncated".into());
    }
    let mut avcc = vec![1, sps[1], sps[2], sps[3], 0xff, 0xe1];
    avcc.extend_from_slice(&(sps.len() as u16).to_be_bytes());
    avcc.extend_from_slice(sps);
    avcc.push(1);
    avcc.extend_from_slice(&(pps.len() as u16).to_be_bytes());
    avcc.extend_from_slice(pps);
    Ok(avcc)
}

fn annex_b_to_avcc(data: &[u8]) -> Result<Vec<u8>, Box<dyn std::error::Error>> {
    let units = split_annex_b(data);
    let mut output = Vec::new();
    for unit in units {
        output.extend_from_slice(&(unit.len() as u32).to_be_bytes());
        output.extend_from_slice(unit);
    }
    Ok(output)
}

fn bytes_to_i16(bytes: &[u8]) -> Vec<i16> {
    bytes
        .chunks_exact(2)
        .map(|pair| i16::from_le_bytes([pair[0], pair[1]]))
        .collect()
}

fn to_yuv420(image: &DynamicImage, width: u32, height: u32) -> Vec<VideoPlane> {
    let image = image
        .resize_exact(width, height, image::imageops::FilterType::Triangle)
        .to_rgb8();
    let mut y = vec![0u8; (width * height) as usize];
    let mut u = vec![0u8; (width / 2 * (height / 2)) as usize];
    let mut v = vec![0u8; (width / 2 * (height / 2)) as usize];
    for row in 0..height {
        for col in 0..width {
            let pixel = image.get_pixel(col, row).0;
            let (red, green, blue) = (pixel[0] as i32, pixel[1] as i32, pixel[2] as i32);
            y[(row * width + col) as usize] =
                ((66 * red + 129 * green + 25 * blue + 128) / 256 + 16).clamp(16, 235) as u8;
        }
    }
    for row in (0..height).step_by(2) {
        for col in (0..width).step_by(2) {
            let pixel = image.get_pixel(col, row).0;
            let (red, green, blue) = (pixel[0] as i32, pixel[1] as i32, pixel[2] as i32);
            let index = ((row / 2) * (width / 2) + col / 2) as usize;
            u[index] =
                ((-38 * red - 74 * green + 112 * blue + 128) / 256 + 128).clamp(16, 240) as u8;
            v[index] =
                ((112 * red - 94 * green - 18 * blue + 128) / 256 + 128).clamp(16, 240) as u8;
        }
    }
    vec![
        VideoPlane {
            stride: width as usize,
            data: y,
        },
        VideoPlane {
            stride: (width / 2) as usize,
            data: u,
        },
        VideoPlane {
            stride: (width / 2) as usize,
            data: v,
        },
    ]
}
