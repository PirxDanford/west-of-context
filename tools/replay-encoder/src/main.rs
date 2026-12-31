use std::env;
use std::fs::{self, File};
use std::io::{BufReader, BufWriter, Read};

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
    audio_pcm_path: String,
    frames: Vec<FrameInput>,
}

#[derive(Deserialize)]
struct FrameInput {
    png_base64: String,
    duration_frames: u32,
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let argument = env::args().nth(1).ok_or("missing job path")?;
    if argument == "--version" || argument == "-version" {
        println!("{}", include_str!("../../../internal/game/VERSION").trim());
        return Ok(());
    }
    let input = fs::read_to_string(argument)?;
    let job: Job = serde_json::from_str(&input)?;
    encode(job)
}

fn encode(job: Job) -> Result<(), Box<dyn std::error::Error>> {
    if job.width == 0
        || job.height == 0
        || job.width % 2 != 0
        || job.height % 2 != 0
        || job.fps == 0
    {
        return Err("invalid video dimensions or frame rate".into());
    }
    let coded_width = job.width.checked_add(15).ok_or("video width overflow")? & !15;
    let coded_height = job.height.checked_add(15).ok_or("video height overflow")? & !15;
    let time_base = TimeBase::new(1, job.fps as i64);
    let mut h264_params = oxideav_core::CodecParameters::video(CodecId::new("h264"));
    h264_params.width = Some(coded_width);
    h264_params.height = Some(coded_height);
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
    let mut pts = 0i64;
    for (index, frame_input) in job.frames.iter().enumerate() {
        if frame_input.duration_frames == 0 {
            continue;
        }
        let png = base64::engine::general_purpose::STANDARD.decode(&frame_input.png_base64)?;
        let image = image::load_from_memory(&png)?;
        let frame = Frame::Video(VideoFrame {
            pts: Some(index as i64),
            planes: to_yuv420(&image, job.width, job.height, coded_width, coded_height),
        });
        video_encoder.send_frame(&frame)?;
        while let Ok(packet) = video_encoder.receive_packet() {
            video_packets.push(packet);
        }
        scene_starts.push((pts, frame_input.duration_frames as i64));
        pts += frame_input.duration_frames as i64;
        println!("{}", 0.25 * (index + 1) as f64 / job.frames.len() as f64);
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
    if coded_width != job.width || coded_height != job.height {
        for packet in &mut video_packets {
            packet.data = crop_h264_packet(
                &packet.data,
                coded_width,
                coded_height,
                job.width,
                job.height,
            )?;
        }
    }
    let hop_bytes = 1024usize * job.audio_channels as usize * 2;
    // Prime each bounded segment with preceding hops to preserve transform overlap.
    const SEGMENT_HOPS: usize = 128;
    const PRIME_HOPS: usize = 2;
    let file = File::open(&job.audio_pcm_path)?;
    let mut remaining = file.metadata()?.len();
    let total_audio_bytes = remaining;
    let mut reader = BufReader::new(file);
    let mut previous: Vec<Vec<u8>> = Vec::new();
    while remaining > 0 {
        let skip = previous.len();
        let mut segment = previous;
        for _ in 0..SEGMENT_HOPS {
            if remaining == 0 {
                break;
            }
            let count = remaining.min(hop_bytes as u64) as usize;
            let mut hop = vec![0; hop_bytes];
            reader.read_exact(&mut hop[..count])?;
            remaining -= count as u64;
            segment.push(hop);
        }
        audio_packets.extend(encode_audio_segment(&job, &segment, skip, remaining == 0)?);
        previous = segment[segment.len().saturating_sub(PRIME_HOPS)..].to_vec();
        println!(
            "{}",
            0.25 + 0.7 * (total_audio_bytes - remaining) as f64 / total_audio_bytes as f64
        );
    }
    eprintln!("T audio {:?}", t0.elapsed());

    let first_video = video_packets
        .first()
        .ok_or("H.264 encoder produced no packets")?;
    let avcc = avcc_from_annex_b(&first_video.data)?;
    let mut video_params = h264_params;
    video_params.width = Some(job.width);
    video_params.height = Some(job.height);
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

// The encoder requires macroblock-aligned input. Signal the visible 4:2:0
// rectangle in every SPS so players display the RFC's exact dimensions.
fn crop_h264_packet(
    data: &[u8],
    coded_width: u32,
    coded_height: u32,
    width: u32,
    height: u32,
) -> Result<Vec<u8>, Box<dyn std::error::Error>> {
    use oxideav_core::bits::BitReader;
    use oxideav_h264::encoder::bitstream::BitWriter;
    use oxideav_h264::encoder::nal::build_nal_unit;
    use oxideav_h264::nal::{parse_nal_unit, NalUnitType};
    use oxideav_h264::sps::Sps;

    let mut result = Vec::new();
    for unit in split_annex_b(data) {
        let nal = parse_nal_unit(unit)?;
        if nal.header.nal_unit_type != NalUnitType::Sps {
            result.extend_from_slice(&[0, 0, 0, 1]);
            result.extend_from_slice(unit);
            continue;
        }
        let sps = Sps::parse(&nal.rbsp)?;
        if !matches!(sps.profile_idc, 66 | 77 | 88)
            || sps.chroma_format_idc != 1
            || sps.pic_order_cnt_type != 0
            || !sps.frame_mbs_only_flag
            || sps.frame_cropping.is_some()
            || (sps.pic_width_in_mbs_minus1 + 1) * 16 != coded_width
            || (sps.pic_height_in_map_units_minus1 + 1) * 16 != coded_height
        {
            return Err("unsupported H.264 sequence parameters for cropping".into());
        }
        let mut reader = BitReader::new(&nal.rbsp);
        reader.skip(24)?;
        for _ in 0..5 {
            let width = reader.read_unary()?;
            reader.skip(width)?;
        }
        reader.skip(1)?;
        for _ in 0..2 {
            let width = reader.read_unary()?;
            reader.skip(width)?;
        }
        reader.skip(2)?;
        let crop_bit = reader.bit_position();
        if reader.read_u1()? != 0 {
            return Err("unexpected H.264 crop flag".into());
        }
        let mut source = BitReader::new(&nal.rbsp);
        let mut output = BitWriter::new();
        for _ in 0..crop_bit {
            output.u(1, source.read_u1()?);
        }
        source.read_u1()?;
        output.u(1, 1);
        output.ue(0);
        output.ue((coded_width - width) / 2);
        output.ue(0);
        output.ue((coded_height - height) / 2);
        while source.bits_remaining() > 0 {
            output.u(1, source.read_u1()?);
        }
        let new_rbsp = output.into_bytes();
        let cropped = Sps::parse(&new_rbsp)?;
        let crop = cropped.frame_cropping.ok_or("H.264 crop was not written")?;
        if crop.right != (coded_width - width) / 2 || crop.bottom != (coded_height - height) / 2 {
            return Err("H.264 crop does not match the requested dimensions".into());
        }
        result.extend_from_slice(&build_nal_unit(
            nal.header.nal_ref_idc,
            NalUnitType::Sps,
            &new_rbsp,
        ));
    }
    Ok(result)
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

#[cfg(test)]
mod tests {
    use super::*;
    use oxideav_h264::encoder::nal::build_nal_unit;
    use oxideav_h264::encoder::sps::{build_baseline_sps_rbsp, BaselineSpsConfig};
    use oxideav_h264::nal::{parse_nal_unit, NalUnitType};
    use oxideav_h264::sps::Sps;

    #[test]
    fn aligns_1080p_without_changing_visible_height() {
        let rbsp = build_baseline_sps_rbsp(&BaselineSpsConfig {
            width_in_mbs: 120,
            height_in_mbs: 68,
            ..Default::default()
        });
        let packet = build_nal_unit(3, NalUnitType::Sps, &rbsp);
        let cropped = crop_h264_packet(&packet, 1920, 1088, 1920, 1080).unwrap();
        let units = split_annex_b(&cropped);
        let nal = parse_nal_unit(units[0]).unwrap();
        let sps = Sps::parse(&nal.rbsp).unwrap();
        let crop = sps.frame_cropping.unwrap();
        assert_eq!((crop.left, crop.right, crop.top, crop.bottom), (0, 0, 0, 4));
    }
}

fn to_yuv420(
    image: &DynamicImage,
    visible_width: u32,
    visible_height: u32,
    width: u32,
    height: u32,
) -> Vec<VideoPlane> {
    let image = image
        .resize_exact(
            visible_width,
            visible_height,
            image::imageops::FilterType::Triangle,
        )
        .to_rgb8();
    let mut y = vec![0u8; (width * height) as usize];
    let mut u = vec![0u8; (width / 2 * (height / 2)) as usize];
    let mut v = vec![0u8; (width / 2 * (height / 2)) as usize];
    for row in 0..height {
        for col in 0..width {
            let pixel = if col < visible_width && row < visible_height {
                image.get_pixel(col, row).0
            } else {
                [0, 0, 0]
            };
            let (red, green, blue) = (pixel[0] as i32, pixel[1] as i32, pixel[2] as i32);
            y[(row * width + col) as usize] =
                ((66 * red + 129 * green + 25 * blue + 128) / 256 + 16).clamp(16, 235) as u8;
        }
    }
    for row in (0..height).step_by(2) {
        for col in (0..width).step_by(2) {
            let pixel = if col < visible_width && row < visible_height {
                image.get_pixel(col, row).0
            } else {
                [0, 0, 0]
            };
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
