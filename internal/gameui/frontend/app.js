const backend = () => window.go?.gameui?.WailsWindow;

const elements = {
  status: document.querySelector('#statusBadge'),
  connectionSection: document.querySelector('#connectionSection'),
  pairingSection: document.querySelector('#pairingSection'),
  statusText: document.querySelector('#statusText'),
  localEndpoint: document.querySelector('#localEndpoint'),
  mcpPort: document.querySelector('#mcpPort'),
  lanDetails: document.querySelector('#lanDetails'),
  copyLocal: document.querySelector('#copyLocal'),
  copyLan: document.querySelector('#copyLan'),
  actionMessage: document.querySelector('#actionMessage'),
  sessionSection: document.querySelector('#sessionSection'),
  gameId: document.querySelector('#gameId'),
  gameVersion: document.querySelector('#gameVersion'),
  storyId: document.querySelector('#storyId'),
  actionCount: document.querySelector('#actionCount'),
  startedAt: document.querySelector('#startedAt'),
  lastPlayedAt: document.querySelector('#lastPlayedAt'),
  latestOutcome: document.querySelector('#latestOutcome'),
  sceneMedia: document.querySelector('#sceneMedia'),
  sceneImage: document.querySelector('#sceneImage'),
  liveSceneName: document.querySelector('#liveSceneName'),
  liveSceneText: document.querySelector('#liveSceneText'),
  liveSceneEntities: document.querySelector('#liveSceneEntities'),
  liveSceneExits: document.querySelector('#liveSceneExits'),
  liveActions: document.querySelector('#liveActions'),
  exportReplay: document.querySelector('#exportReplay'),
  replayDialog: document.querySelector('#replayDialog'),
  closeReplay: document.querySelector('#closeReplay'),
  replayFrame: document.querySelector('#replayFrame'),
  replayOutcome: document.querySelector('#replayOutcome'),
  replayStepCount: document.querySelector('#replayStepCount'),
  previousReplayStep: document.querySelector('#previousReplayStep'),
  nextReplayStep: document.querySelector('#nextReplayStep'),
  lastReplayStep: document.querySelector('#lastReplayStep'),
  replayPacing: document.querySelector('#replayPacing'),
  replayVolume: document.querySelector('#replayVolume'),
  replayVolumeValue: document.querySelector('#replayVolumeValue'),
  muteReplayAudio: document.querySelector('#muteReplayAudio'),
  introTitle: document.querySelector('#introTitle'),
  introDisclaimer: document.querySelector('#introDisclaimer'),
  replayProgress: document.querySelector('#replayProgress'),
  replayMessage: document.querySelector('#replayMessage'),
  cancelReplayExport: document.querySelector('#cancelReplayExport'),
  createReplayVideo: document.querySelector('#createReplayVideo'),
  storyCount: document.querySelector('#storyCount'),
  lastOperation: document.querySelector('#lastOperation'),
  textScale: document.querySelector('#textScale'),
  textScaleValue: document.querySelector('#textScaleValue')
};

let refreshing = false;
let setupOverride = null;
let lastHadSession = null;
let pendingAction = false;
let lastSceneKey = '';
let selectedReplayGameID = '';
let replay = { index: 0, total: 0, visited: new Set(), manualDurations: [], shownAt: 0, loading: false, exporting: false };

function showMessage(message, isError = false) {
  elements.actionMessage.textContent = message;
  elements.actionMessage.classList.toggle('error-message', isError);
}

function setTextScale(value) {
  const scale = Math.max(80, Math.min(160, Number(value)));
  document.documentElement.style.setProperty('--scale', String(scale / 100));
  elements.textScale.value = String(scale);
  elements.textScaleValue.value = `${scale}%`;
  localStorage.setItem('west-of-context-text-scale', String(scale));
}

async function refresh() {
  if (refreshing || !backend()) return;
  refreshing = true;
  try {
    const data = await backend().GetDashboardState();
    elements.statusText.textContent = data.connection.message || (data.connection.listening ? 'MCP listener ready' : 'MCP listener unavailable');
    elements.status.dataset.state = data.connection.listening ? 'ready' : 'error';
    elements.localEndpoint.textContent = data.connection.localURL || 'Unavailable';
    if ((document.activeElement !== elements.mcpPort || !elements.mcpPort.value) && data.connection.port) elements.mcpPort.value = String(data.connection.port);
    elements.mcpPort.disabled = !data.connection.listening;
    const lanURLs = data.connection.lanURLs || [];
    elements.lanDetails.textContent = data.connection.lanEnabled
      ? (lanURLs.length ? `LAN endpoint: ${lanURLs.join(', ')}` : 'No private network address was found.')
      : 'Local network access is unavailable; local connections still work.';
    elements.copyLocal.disabled = !data.connection.listening;
    elements.copyLan.disabled = !data.connection.listening || !data.connection.lanEnabled || lanURLs.length === 0;
    elements.storyCount.textContent = `${data.storylineCount} ${data.storylineCount === 1 ? 'story' : 'stories'} installed`;
    elements.lastOperation.textContent = data.latestOperation || 'Ready';
    renderSession(data);
  } catch {
    elements.statusText.textContent = 'Could not read connection status';
    elements.status.dataset.state = 'error';
  } finally {
    refreshing = false;
  }
}

function applySetupVisibility(hasSession) {
  if (hasSession !== lastHadSession) {
    lastHadSession = hasSession;
    setupOverride = null;
  }
  const open = setupOverride ?? !hasSession;
  elements.connectionSection.hidden = !open;
  elements.pairingSection.hidden = !open;
  elements.status.setAttribute('aria-expanded', String(open));
}

elements.status.addEventListener('click', () => {
  setupOverride = elements.connectionSection.hidden;
  applySetupVisibility(lastHadSession);
});

function formatSessionTime(value) {
  const date = value ? new Date(value) : null;
  return date && !Number.isNaN(date.getTime()) ? date.toLocaleString() : '-';
}

function renderSession(data) {
  applySetupVisibility(Boolean(data.session));
  if (!data.session) {
    lastSceneKey = '';
    selectedReplayGameID = '';
    elements.sessionSection.hidden = true;
    elements.latestOutcome.textContent = 'No action result yet.';
    elements.sceneMedia.hidden = true;
    elements.sceneImage.removeAttribute('src');
    return;
  }
  const session = data.session;
  selectedReplayGameID = session.gameId;
  elements.sessionSection.hidden = false;
  elements.gameId.textContent = session.gameId;
  elements.gameVersion.textContent = session.gameVersion;
  elements.storyId.textContent = session.storyId;
  elements.startedAt.textContent = formatSessionTime(session.startedAt);
  elements.lastPlayedAt.textContent = formatSessionTime(session.lastPlayedAt);
  elements.actionCount.textContent = `${session.actionCount} ${session.actionCount === 1 ? 'action' : 'actions'}`;
  const outcome = data.latestOutcome || 'No action result yet.';
  if (elements.latestOutcome.textContent !== outcome) elements.latestOutcome.textContent = outcome;
  renderLive(data);
  const sceneKey = `${session.gameId}:${session.stateRevision}:${data.sceneSequence}`;
  if (sceneKey === lastSceneKey) return;
  lastSceneKey = sceneKey;
  elements.sceneMedia.hidden = true;
  elements.sceneImage.removeAttribute('src');
  backend().GetScenePresentation().then((media) => {
    if (sceneKey !== lastSceneKey) return;
    if (!media || media.gameId !== session.gameId || media.stateRevision !== session.stateRevision) {
      elements.sceneMedia.hidden = true;
      elements.sceneImage.removeAttribute('src');
      return;
    }
    elements.sceneImage.src = `data:${media.mimeType};base64,${media.dataBase64}`;
    elements.sceneMedia.hidden = false;
  }).catch(() => {
    if (sceneKey !== lastSceneKey) return;
    elements.sceneMedia.hidden = true;
    elements.sceneImage.removeAttribute('src');
  });
}

function setText(element, text) {
  if (element.textContent !== text) element.textContent = text;
}

let liveActionsKey = '';

function renderLive(data) {
  const scene = data.scene;
  setText(elements.liveSceneName, scene?.name || '-');
  setText(elements.liveSceneText, scene?.description || '');
  setText(elements.liveSceneEntities, scene?.entities?.length ? `Here: ${scene.entities.join(', ')}` : '');
  setText(elements.liveSceneExits, scene?.exits?.length ? `Exits: ${scene.exits.join(' | ')}` : '');
  const actions = data.recentActions || [];
  const key = actions.map((action) => `${action.number}:${action.status}`).join(',');
  if (key === liveActionsKey) return;
  liveActionsKey = key;
  elements.liveActions.replaceChildren(...actions.map((action) => {
    const item = document.createElement('li');
    item.value = action.number;
    if (action.status !== 'applied') item.classList.add('rejected');
    const command = document.createElement('code');
    command.textContent = action.command;
    item.append(command, ` ${action.outcome || ''}`);
    return item;
  }));
}

async function copySetup(useLAN) {
  if (pendingAction) return;
  pendingAction = true;
  try {
    await backend().CopyMCPSetup(useLAN);
    showMessage('MCP setup copied. Paste it into your MCP client configuration.');
  } catch {
    showMessage('Could not copy MCP setup. Check listener and clipboard availability.', true);
  } finally {
    pendingAction = false;
  }
}

elements.copyLocal.addEventListener('click', () => copySetup(false));
elements.copyLan.addEventListener('click', () => copySetup(true));
elements.mcpPort.addEventListener('change', async () => {
  if (pendingAction) return;
  const port = Number(elements.mcpPort.value);
  if (!Number.isInteger(port) || port < 1024 || port > 65535) {
    showMessage('Enter a port between 1024 and 65535.', true);
    elements.mcpPort.blur();
    await refresh();
    return;
  }
  pendingAction = true;
  try {
    await backend().SetMCPPort(port);
    showMessage(`MCP port is now ${port}. Copy the new setup into your MCP client.`);
  } catch (error) {
    showMessage(String(error?.message || error || 'Could not change the port.'), true);
  } finally {
    pendingAction = false;
    elements.mcpPort.blur();
    await refresh();
  }
});
elements.mcpPort.addEventListener('keydown', (event) => {
  if (event.key === 'Enter') elements.mcpPort.blur();
});

document.querySelector('#rotateToken').addEventListener('click', async () => {
  if (pendingAction) return;
  if (!window.confirm('Rotate the pairing token? Existing MCP client configurations will stop connecting until updated.')) return;
  pendingAction = true;
  try {
    await backend().RotatePairingToken();
    showMessage('Pairing token rotated. Copy updated setup for your MCP client.');
  } catch {
    showMessage('Could not rotate the token. Check the OS credential store.', true);
  } finally {
    pendingAction = false;
  }
});

elements.textScale.addEventListener('input', () => setTextScale(elements.textScale.value));

function replaySettings() {
  return {
    pacing: elements.replayPacing.value,
    audioMuted: elements.muteReplayAudio.checked,
    audioVolume: Number(elements.replayVolume.value) / 100,
    includeTitle: elements.introTitle.checked,
    includeDisclaimer: elements.introDisclaimer.checked,
    manualDurations: replay.manualDurations
  };
}

function hasReplayIntro() {
  return elements.introTitle.checked || elements.introDisclaimer.checked;
}

function actionIndexForPreview(index) {
  return index - (hasReplayIntro() ? 1 : 0);
}

function updateReplayReviewControls() {
  elements.previousReplayStep.disabled = replay.index <= 0 || replay.loading || replay.exporting;
  elements.nextReplayStep.disabled = replay.index >= replay.total - 1 || replay.loading || replay.exporting;
  elements.lastReplayStep.disabled = elements.nextReplayStep.disabled || replay.index >= replay.total - 1;
  elements.replayStepCount.textContent = replay.total
    ? `${replay.index + 1} of ${replay.total}`
    : 'No replay frames';
  const reviewed = replay.total > 0 && replay.visited.size >= replay.total;
  elements.createReplayVideo.disabled = !reviewed || replay.loading || replay.exporting;
  elements.createReplayVideo.textContent = replay.exporting
    ? 'Exporting video'
    : (reviewed ? 'Create MP4' : 'Review every scene to export');
}

function recordCurrentManualDuration() {
  if (elements.replayPacing.value !== 'click') return;
  const actionIndex = actionIndexForPreview(replay.index);
  if (actionIndex < 0) return;
  const elapsed = Math.max(0.5, Math.min(300, (performance.now() - replay.shownAt) / 1000));
  replay.manualDurations[actionIndex] = elapsed;
}

async function showReplayStep(index, recordDuration = false) {
  if (replay.loading || replay.exporting || !selectedReplayGameID) return;
  if (recordDuration) recordCurrentManualDuration();
  replay.loading = true;
  replay.index = index;
  updateReplayReviewControls();
  elements.replayMessage.textContent = 'Preparing preview';
  try {
    const preview = await backend().GetReplayPreview(selectedReplayGameID, index, replaySettings());
    replay.total = preview.total;
    replay.visited.add(index);
    elements.replayFrame.src = `data:${preview.frameMime};base64,${preview.frameBase64}`;
    elements.replayOutcome.textContent = preview.isIntro ? 'Optional intro' : (preview.outcome || 'No text for this action.');
    elements.replayStepCount.textContent = preview.isIntro
      ? `Intro, 1 of ${preview.total}`
      : `${preview.action ? `Action ${preview.action}, ` : ''}${index + 1} of ${preview.total}`;
    elements.replayMessage.textContent = '';
    replay.shownAt = performance.now();
  } catch (error) {
    elements.replayMessage.textContent = String(error?.message || error);
  } finally {
    replay.loading = false;
    updateReplayReviewControls();
  }
}

function resetReplayReview() {
  replay = { index: 0, total: 0, visited: new Set(), manualDurations: [], shownAt: 0, loading: false, exporting: false };
  elements.replayFrame.removeAttribute('src');
  elements.createReplayVideo.disabled = true;
  showReplayStep(0);
}

elements.exportReplay.addEventListener('click', () => {
  if (!selectedReplayGameID || !backend()) return;
  elements.replayDialog.showModal();
  resetReplayReview();
});
elements.closeReplay.addEventListener('click', () => elements.replayDialog.close());
elements.replayDialog.addEventListener('cancel', () => {
  if (replay.exporting) {
    backend().CancelReplayExport();
  }
});
elements.previousReplayStep.addEventListener('click', () => showReplayStep(replay.index - 1));
elements.nextReplayStep.addEventListener('click', () => showReplayStep(replay.index + 1, true));
elements.lastReplayStep.addEventListener('click', async () => {
  if (replay.loading || replay.exporting || replay.total < 1) return;
  recordCurrentManualDuration();
  // Skipped scenes count as reviewed; click pacing gets a default duration for them.
  for (let index = 0; index < replay.total; index++) {
    replay.visited.add(index);
    const actionIndex = index - (hasReplayIntro() ? 1 : 0);
    if (actionIndex >= 0 && replay.manualDurations[actionIndex] === undefined) {
      replay.manualDurations[actionIndex] = 2;
    }
  }
  await showReplayStep(replay.total - 1);
});
elements.introTitle.addEventListener('change', resetReplayReview);
elements.introDisclaimer.addEventListener('change', resetReplayReview);
elements.replayPacing.addEventListener('change', resetReplayReview);
elements.replayVolume.addEventListener('input', () => {
  elements.replayVolumeValue.value = `${elements.replayVolume.value}%`;
});

elements.createReplayVideo.addEventListener('click', async () => {
  if (replay.exporting || replay.visited.size < replay.total) return;
  if (elements.replayPacing.value === 'click') recordCurrentManualDuration();
  replay.exporting = true;
  elements.replayMessage.textContent = 'Choose a destination for the MP4';
  elements.replayProgress.hidden = false;
  elements.replayProgress.value = 0;
  elements.cancelReplayExport.hidden = false;
  updateReplayReviewControls();
  try {
    const outputPath = await backend().ExportReplay(selectedReplayGameID, replaySettings());
    elements.replayMessage.textContent = outputPath ? `Saved ${outputPath}` : 'Export canceled';
  } catch (error) {
    elements.replayMessage.textContent = String(error?.message || error);
  } finally {
    replay.exporting = false;
    elements.cancelReplayExport.hidden = true;
    updateReplayReviewControls();
  }
});

elements.cancelReplayExport.addEventListener('click', () => {
  backend().CancelReplayExport();
  elements.replayMessage.textContent = 'Canceling export';
});

window.runtime?.EventsOn?.('replay-export-progress', (progress) => {
  elements.replayProgress.value = Math.max(0, Math.min(1, Number(progress) || 0));
});
window.runtime?.EventsOn?.('replay-export-finished', (message) => {
  elements.replayMessage.textContent = String(message);
});

setTextScale(localStorage.getItem('west-of-context-text-scale') || elements.textScale.value);
refresh();
setInterval(refresh, 800);
