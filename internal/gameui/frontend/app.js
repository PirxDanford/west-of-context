const backend = () => window.go?.gameui?.WailsWindow;

document.querySelector('#playView').append(document.querySelector('#playViewTemplate').content.cloneNode(true));

const elements = {
  status: document.querySelector('#statusBadge'),
  reportIssue: document.querySelector('#reportIssue'),
  reportDialog: document.querySelector('#reportDialog'),
  closeReport: document.querySelector('#closeReport'),
  reportText: document.querySelector('#reportText'),
  reportMessage: document.querySelector('#reportMessage'),
  copyReport: document.querySelector('#copyReport'),
  openIssue: document.querySelector('#openIssue'),
  connectionSection: document.querySelector('#connectionSection'),
  connectionApproval: document.querySelector('#connectionApproval'),
  approvalDetails: document.querySelector('#approvalDetails'),
  approvalMessage: document.querySelector('#approvalMessage'),
  approveConnection: document.querySelector('#approveConnection'),
  denyConnection: document.querySelector('#denyConnection'),
  pairingSection: document.querySelector('#pairingSection'),
  statusText: document.querySelector('#statusText'),
  localEndpoint: document.querySelector('#localEndpoint'),
  mcpPort: document.querySelector('#mcpPort'),
  lanDetails: document.querySelector('#lanDetails'),
  toggleLan: document.querySelector('#toggleLan'),
  selectedPeer: document.querySelector('#selectedPeer'),
  bridgeError: document.querySelector('#bridgeError'),
  releaseConnection: document.querySelector('#releaseConnection'),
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
  replayGame: document.querySelector('#replayGame'),
  closeReplay: document.querySelector('#closeReplay'),
  replayFrame: document.querySelector('#replayFrame'),
  replayScene: document.querySelector('#replayScene'),
  replayDetails: document.querySelector('#replayDetails'),
  replaySceneDetails: document.querySelector('#replaySceneDetails'),
  replayActions: document.querySelector('#replayActions'),
  replayAudio: document.querySelector('#replayAudio'),
  replayOutcome: document.querySelector('#replayOutcome'),
  replayStepCount: document.querySelector('#replayStepCount'),
  previousReplayStep: document.querySelector('#previousReplayStep'),
  nextReplayStep: document.querySelector('#nextReplayStep'),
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
let currentApproval = null;
let approvingConnection = false;
let lastSceneKey = '';
let reportRequest = 0;
let reportSession = 0;
let selectedReplayGameID = '';
let replaySession = 0;
let replayRequest = 0;
let replay = { index: 0, total: 0, visited: new Set(), manualDurations: [], shownAt: 0, loading: false, exporting: false };

function showMessage(message, isError = false) {
  elements.actionMessage.textContent = message;
  elements.actionMessage.classList.toggle('error-message', isError);
}

elements.reportIssue.addEventListener('click', async () => {
  const request = ++reportRequest;
  reportSession = 0;
  elements.reportText.textContent = 'Preparing report...';
  elements.reportMessage.textContent = '';
  elements.copyReport.disabled = true;
  elements.reportDialog.showModal();
  try {
    if (!backend()) throw new Error('The game application is unavailable.');
    const session = await backend().BeginDiagnosticReport();
    if (request !== reportRequest) {
      await backend().CloseDiagnosticReport(session);
      return;
    }
    reportSession = session;
    const report = await backend().GetDiagnosticReport(session);
    if (request !== reportRequest) {
      await backend().CloseDiagnosticReport(session);
      return;
    }
    if (typeof report !== 'string' || !report.trim()) throw new Error('The report is empty.');
    elements.reportText.textContent = report;
    elements.copyReport.disabled = false;
    elements.openIssue.disabled = false;
  } catch (error) {
    if (request !== reportRequest) return;
    elements.reportText.textContent = '';
    elements.reportMessage.textContent = `Could not prepare the report: ${String(error?.message || error)}`;
    elements.openIssue.disabled = true;
  }
});

elements.closeReport.addEventListener('click', () => elements.reportDialog.close());
elements.reportDialog.addEventListener('close', () => {
  const session = reportSession;
  reportSession = 0;
  reportRequest++;
  if (session) backend()?.CloseDiagnosticReport(session);
  elements.reportText.textContent = '';
  elements.reportMessage.textContent = '';
  elements.copyReport.disabled = true;
  elements.openIssue.disabled = true;
});

elements.copyReport.addEventListener('click', async () => {
  try {
    await backend().CopyDiagnosticReport(reportSession, elements.reportText.textContent);
    if (elements.reportDialog.open) elements.reportMessage.textContent = 'Report copied. Paste it into the GitHub issue after reviewing it.';
  } catch (error) {
    if (elements.reportDialog.open) elements.reportMessage.textContent = `Could not copy the report: ${String(error?.message || error)}`;
  }
});

elements.openIssue.addEventListener('click', async () => {
  if (!window.confirm('Open GitHub? Issues are public and linked to your GitHub account. You must review and submit the issue yourself.')) return;
  try {
    await backend().OpenIssueForm(reportSession);
    if (elements.reportDialog.open) elements.reportMessage.textContent = 'GitHub opened. Paste the report, review the issue, and submit it yourself.';
  } catch (error) {
    if (elements.reportDialog.open) elements.reportMessage.textContent = `Could not open GitHub: ${String(error?.message || error)}`;
  }
});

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
      : 'Local network access is disabled; local connections still work.';
    elements.toggleLan.disabled = !data.connection.listening;
    elements.toggleLan.textContent = data.connection.lanEnabled ? 'Disable LAN' : 'Enable LAN';
    elements.toggleLan.dataset.enabled = String(Boolean(data.connection.lanEnabled));
    elements.copyLocal.disabled = !data.connection.listening;
    elements.copyLan.disabled = !data.connection.listening || !data.connection.lanEnabled || lanURLs.length === 0;
    elements.selectedPeer.textContent = data.connection.selectedPeer
      ? `Selected address: ${data.connection.selectedPeer}`
      : 'No address selected.';
    elements.bridgeError.textContent = data.connection.bridgeError || '';
    elements.releaseConnection.disabled = !data.connection.selectedPeer;
    const approval = data.connection.approval || null;
    if (approval?.id !== currentApproval?.id) elements.approvalMessage.textContent = '';
    currentApproval = approval;
    elements.connectionApproval.hidden = !approval;
    if (approval) {
      elements.approvalDetails.textContent = approval.current
        ? `Allow ${approval.address} to take over from ${approval.current}? Started work will finish first.`
        : `Allow the nonlocal address ${approval.address} to connect?`;
    }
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

function renderPlayContent(root, data) {
  const scene = data.scene;
  setText(root.querySelector('#latestOutcome'), data.latestOutcome || 'No action result yet.');
  setText(root.querySelector('#liveSceneName'), scene?.name || '-');
  setText(root.querySelector('#liveSceneText'), scene?.description || '');
  setText(root.querySelector('#liveSceneEntities'), scene?.entities?.length ? `Here: ${scene.entities.join(', ')}` : '');
  setText(root.querySelector('#liveSceneExits'), scene?.exits?.length ? `Exits: ${scene.exits.join(' | ')}` : '');
  const map = data.discoveredMap || [];
  root.querySelector('#discoveredMap').hidden = !map.length;
  const mapList = root.querySelector('#discoveredMapLocations');
  const mapKey = JSON.stringify(map);
  if (mapKey !== mapList.dataset.mapKey) {
    mapList.dataset.mapKey = mapKey;
    mapList.replaceChildren(...map.map((location) => {
      const item = document.createElement('li');
      const exits = (location.exits || []).map((exit) => `${exit.direction}: ${exit.name || 'unexplored'}`).join(' | ');
      item.textContent = exits ? `${location.name} — ${exits}` : location.name;
      return item;
    }));
  }
  const actions = data.recentActions || [];
  const key = JSON.stringify(actions);
  const list = root.querySelector('#liveActions');
  if (key === list.dataset.actionsKey) return;
  list.dataset.actionsKey = key;
  list.replaceChildren(...actions.map((action) => {
    const item = document.createElement('li');
    item.value = action.number;
    if (action.status !== 'applied') item.classList.add('rejected');
    const command = document.createElement('code');
    command.textContent = action.command;
    item.append(command, ` ${action.outcome || ''}`);
    return item;
  }));
}

function renderLive(data) {
  const root = document.querySelector('#playView');
  renderPlayContent(root, data);
  const controls = root.querySelector('#playControls');
  const key = JSON.stringify([data.playtest, data.session.gameId, data.availableExits, data.puzzles]);
  if (controls.dataset.key === key) return;
  controls.dataset.key = key;
  controls.replaceChildren();
  if (!data.playtest) return;
  const actionStatus = document.createElement('p');
  actionStatus.setAttribute('role', 'status');
  const act = async (action, target, answer = '') => {
    if (controls.dataset.busy === 'true') return;
    controls.dataset.busy = 'true';
    controls.querySelectorAll('button').forEach(button => { button.disabled = true; });
    try {
      const result = await backend().PlayAction(data.session.gameId, action, target, answer);
      if (result.status === 'rejected') {
        actionStatus.textContent = result.reason || result.outcome;
        showMessage(actionStatus.textContent, true);
      } else {
        actionStatus.textContent = '';
        showMessage('');
      }
      await refresh();
    } catch (error) {
      actionStatus.textContent = error.message || String(error);
      showMessage(actionStatus.textContent, true);
    } finally {
      controls.dataset.busy = 'false';
      controls.querySelectorAll('button').forEach(button => { button.disabled = false; });
    }
  };
  if (data.availableExits?.length) {
    const navigation = document.createElement('div');
    navigation.setAttribute('aria-label', 'Move through an exit');
    for (const exit of data.availableExits) {
      const button = document.createElement('button');
      button.type = 'button';
      button.textContent = `Go ${exit.direction}`;
      button.addEventListener('click', () => act('move', exit.direction));
      navigation.append(button);
    }
    controls.append(navigation);
  }
  for (const puzzle of data.puzzles || []) {
    const section = document.createElement('section');
    const prompt = document.createElement('h3');
    prompt.textContent = puzzle.prompt;
    section.append(prompt);
    if (puzzle.hint) {
      const hint = document.createElement('p');
      hint.textContent = `Hint: ${puzzle.hint}`;
      section.append(hint);
    }
    if (puzzle.solved) {
      section.append('Solved');
    } else if (puzzle.attempt_limit && puzzle.attempts >= puzzle.attempt_limit) {
      section.append('No attempts remaining');
    } else {
      const form = document.createElement('form');
      const answer = document.createElement(puzzle.choices?.length ? 'select' : 'input');
      answer.setAttribute('aria-label', `Answer: ${puzzle.prompt}`);
      answer.required = true;
      for (const choice of puzzle.choices || []) {
        const option = document.createElement('option');
        option.value = choice;
        option.textContent = choice;
        answer.append(option);
      }
      const submit = document.createElement('button');
      submit.type = 'submit';
      submit.textContent = 'Submit answer';
      form.append(answer, submit);
      form.addEventListener('submit', (event) => {
        event.preventDefault();
        act('answer', puzzle.id, answer.value);
      });
      section.append(form);
    }
    if (puzzle.can_request_hint) {
      const hintButton = document.createElement('button');
      hintButton.type = 'button';
      hintButton.textContent = 'Request hint';
      hintButton.addEventListener('click', () => act('hint', puzzle.id));
      section.append(hintButton);
    }
    controls.append(section);
  }
  controls.append(actionStatus);
}

async function renderReplayPlayView(preview) {
  const root = document.createElement('div');
  root.className = 'replay-capture';
  root.setAttribute('aria-hidden', 'true');
  root.style.cssText = 'position:absolute;left:-10000px;top:0;width:920px;';
  root.append(document.querySelector('#playViewTemplate').content.cloneNode(true));
  renderPlayContent(root, {
    scene: { name: preview.sceneName, description: preview.sceneText, entities: preview.sceneEntities, exits: preview.sceneExits },
    latestOutcome: preview.outcome,
    recentActions: preview.recentActions
  });
  const media = root.querySelector('#sceneMedia');
  const image = root.querySelector('#sceneImage');
  if (preview.imageBase64) {
    if (!['image/png', 'image/jpeg'].includes(preview.imageMimeType)) throw new Error('Unsupported saved replay image.');
    image.src = `data:${preview.imageMimeType};base64,${preview.imageBase64}`;
    await image.decode();
    media.hidden = false;
  }
  document.body.append(root);
  try {
    const height = Math.max(540, Math.ceil(root.getBoundingClientRect().height) + 40);
    if (height > 16384) throw new Error('Replay view is too large to render.');
    const css = Array.from(document.styleSheets, (sheet) =>
      Array.from(sheet.cssRules, (rule) => rule.cssText).join('\n')).join('\n');
    const svgNS = 'http://www.w3.org/2000/svg';
    const htmlNS = 'http://www.w3.org/1999/xhtml';
    const xml = document.implementation.createDocument(svgNS, 'svg');
    const svg = xml.documentElement;
    svg.setAttribute('width', '960');
    svg.setAttribute('height', String(height));
    svg.setAttribute('viewBox', `0 0 960 ${height}`);
    const foreign = xml.createElementNS(svgNS, 'foreignObject');
    foreign.setAttribute('width', '960');
    foreign.setAttribute('height', String(height));
    const container = xml.createElementNS(htmlNS, 'div');
    container.setAttribute('style', `--scale:${document.documentElement.style.getPropertyValue('--scale') || '1'};font-size:calc(16px * var(--scale));font-family:"Segoe UI","Noto Sans",sans-serif;color:#eef4ef;`);
    const style = xml.createElementNS(htmlNS, 'style');
    style.textContent = css;
    const copy = root.cloneNode(true);
    copy.style.cssText = 'width:920px;margin:20px;';
    container.append(style, copy);
    foreign.append(container);
    svg.append(foreign);
    const rendered = new Image();
    rendered.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(new XMLSerializer().serializeToString(svg))}`;
    await rendered.decode();
    const canvas = document.createElement('canvas');
    canvas.width = 1920;
    canvas.height = 1080;
    const context = canvas.getContext('2d');
    context.fillStyle = '#101817';
    context.fillRect(0, 0, canvas.width, canvas.height);
    const scale = Math.min(2, 1080 / height);
    const width = 960 * scale;
    context.drawImage(rendered, (1920 - width) / 2, 0, width, height * scale);
    return canvas.toDataURL('image/png').split(',')[1];
  } finally {
    root.remove();
  }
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
elements.toggleLan.addEventListener('click', async () => {
  if (pendingAction) return;
  const enable = elements.toggleLan.dataset.enabled !== 'true';
  if (enable && !window.confirm('Enable LAN access? Plain HTTP lets others on your network see the pairing token and game data, even before approval. Use only a trusted LAN; never expose this port publicly.')) return;
  pendingAction = true;
  try {
    await backend().SetLANAccess(enable);
    showMessage(enable ? 'LAN access enabled for trusted networks.' : 'LAN access disabled.');
  } catch (error) {
    showMessage(String(error?.message || error || 'Could not change LAN access.'), true);
  } finally {
    pendingAction = false;
    await refresh();
  }
});
elements.releaseConnection.addEventListener('click', async () => {
  if (pendingAction) return;
  if (!window.confirm('Release this address? Started work will finish before another address is admitted.')) return;
  pendingAction = true;
  try {
    await backend().ReleaseMCPAccess();
    showMessage('Address released.');
  } catch (error) {
    showMessage(String(error?.message || error || 'Could not release the address.'), true);
  } finally {
    pendingAction = false;
    await refresh();
  }
});
async function decideConnection(approve) {
  if (!currentApproval || approvingConnection) return;
  approvingConnection = true;
  elements.approveConnection.disabled = true;
  elements.denyConnection.disabled = true;
  try {
    await backend().DecideMCPAccess(currentApproval.id, approve);
  } catch (error) {
    elements.approvalMessage.textContent = String(error?.message || error || 'Could not process approval.');
  } finally {
    approvingConnection = false;
    elements.approveConnection.disabled = false;
    elements.denyConnection.disabled = false;
    await refresh();
  }
}
elements.approveConnection.addEventListener('click', () => decideConnection(true));
elements.denyConnection.addEventListener('click', () => decideConnection(false));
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

document.querySelector('#revokeToken').addEventListener('click', async () => {
  if (pendingAction) return;
  if (!window.confirm('Revoke the pairing token? HTTP clients will be blocked until you rotate the token to create a new setup.')) return;
  pendingAction = true;
  try {
    await backend().RevokePairingToken();
    showMessage('Pairing token revoked. Rotate it to create a new setup.');
  } catch {
    showMessage('Could not revoke the token. Check the OS credential store.', true);
  } finally {
    pendingAction = false;
    await refresh();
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
  elements.previousReplayStep.disabled = elements.replayPacing.value === 'click' || replay.index <= 0 || replay.loading || replay.exporting;
  elements.nextReplayStep.disabled = replay.index >= replay.total - 1 || replay.loading || replay.exporting;
  elements.replayGame.disabled = replay.loading || replay.exporting;
  elements.replayPacing.disabled = replay.loading || replay.exporting;
  elements.introTitle.disabled = replay.loading || replay.exporting;
  elements.introDisclaimer.disabled = replay.loading || replay.exporting;
  elements.replayVolume.disabled = replay.exporting;
  elements.muteReplayAudio.disabled = replay.exporting;
  elements.closeReplay.disabled = replay.exporting;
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
  const elapsed = Math.max(1 / 30, (performance.now() - replay.shownAt) / 1000);
  replay.manualDurations[actionIndex] = elapsed;
}

async function showReplayStep(index, recordDuration = false) {
  if (replay.loading || replay.exporting || !replaySession) return;
  const session = replaySession;
  const request = replayRequest;
  if (recordDuration) recordCurrentManualDuration();
  replay.loading = true;
  replay.index = index;
  updateReplayReviewControls();
  elements.replayMessage.textContent = 'Preparing preview';
  try {
    const preview = await backend().GetReplayPreview(session, index, replaySettings());
    if (request !== replayRequest || session !== replaySession || !elements.replayDialog.open) return;
    const frame = preview.isIntro ? preview.frameBase64 : await renderReplayPlayView(preview);
    if (request !== replayRequest || session !== replaySession || !elements.replayDialog.open) return;
    if (!preview.isIntro) await backend().StoreReplayFrame(session, actionIndexForPreview(index), frame);
    if (request !== replayRequest || session !== replaySession || !elements.replayDialog.open) return;
    replay.total = preview.total;
    replay.visited.add(index);
    elements.replayFrame.src = `data:image/png;base64,${frame}`;
    elements.replayScene.textContent = [preview.sceneName, preview.sceneText].filter(Boolean).join(': ');
    elements.replayOutcome.textContent = preview.isIntro ? 'Optional intro' : (preview.outcome || 'No text for this action.');
    elements.replayDetails.hidden = Boolean(preview.isIntro);
    elements.replaySceneDetails.textContent = [
      preview.sceneEntities?.length ? `Here: ${preview.sceneEntities.join(', ')}` : '',
      preview.sceneExits?.length ? `Exits: ${preview.sceneExits.join(' | ')}` : ''
    ].filter(Boolean).join(' — ');
    elements.replayActions.replaceChildren(...(preview.recentActions || []).map((action) => {
      const item = document.createElement('li');
      item.value = action.number;
      const status = action.status === 'applied' ? '' : ` (${action.status})`;
      item.textContent = `${action.command}${status} ${action.outcome || ''}`;
      return item;
    }));
    elements.replayAudio.replaceChildren(...(preview.audio || []).map((clip) => {
      const audio = document.createElement('audio');
      audio.controls = true;
      audio.setAttribute('aria-label', 'Review saved audio');
      audio.src = `data:${clip.mimeType};base64,${clip.dataBase64}`;
      return audio;
    }));
    elements.replayStepCount.textContent = preview.isIntro
      ? `Intro, 1 of ${preview.total}`
      : `${preview.action ? `Action ${preview.action}, ` : ''}${index + 1} of ${preview.total}`;
    elements.replayMessage.textContent = '';
    replay.shownAt = performance.now();
  } catch (error) {
    if (request === replayRequest && session === replaySession) elements.replayMessage.textContent = String(error?.message || error);
  } finally {
    if (request === replayRequest && session === replaySession) {
      replay.loading = false;
      updateReplayReviewControls();
    }
  }
}

function resetReplayReview() {
  replay = { index: 0, total: 0, visited: new Set(), manualDurations: [], shownAt: 0, loading: false, exporting: false };
  elements.replayFrame.removeAttribute('src');
  elements.replayScene.textContent = '';
  elements.replaySceneDetails.textContent = '';
  elements.replayActions.replaceChildren();
  elements.replayAudio.replaceChildren();
  elements.createReplayVideo.disabled = true;
  showReplayStep(0);
}

async function beginReplayReview() {
  const request = ++replayRequest;
  const previous = replaySession;
  replaySession = 0;
  if (previous) await backend().CloseReplayReview(previous);
  if (request !== replayRequest || !elements.replayDialog.open) return;
  replay = { index: 0, total: 0, visited: new Set(), manualDurations: [], shownAt: 0, loading: true, exporting: false };
  elements.replayFrame.removeAttribute('src');
  elements.replayScene.textContent = '';
  elements.replaySceneDetails.textContent = '';
  elements.replayActions.replaceChildren();
  elements.replayOutcome.textContent = '';
  elements.replayAudio.replaceChildren();
  elements.replayMessage.textContent = 'Preparing replay snapshot';
  updateReplayReviewControls();
  try {
    const session = await backend().BeginReplayReview(elements.replayGame.value);
    if (request !== replayRequest || !elements.replayDialog.open) {
      await backend().CloseReplayReview(session);
      return;
    }
    replaySession = session;
    resetReplayReview();
  } catch (error) {
    if (request === replayRequest) {
      replay.loading = false;
      elements.replayMessage.textContent = String(error?.message || error);
      updateReplayReviewControls();
    }
  }
}

elements.exportReplay.addEventListener('click', async () => {
  if (!backend()) return;
  const request = ++replayRequest;
  replay = { index: 0, total: 0, visited: new Set(), manualDurations: [], shownAt: 0, loading: true, exporting: false };
  elements.replayGame.replaceChildren();
  elements.replayFrame.removeAttribute('src');
  elements.replayScene.textContent = '';
  elements.replaySceneDetails.textContent = '';
  elements.replayActions.replaceChildren();
  elements.replayOutcome.textContent = '';
  elements.replayAudio.replaceChildren();
  elements.replayMessage.textContent = 'Loading saved games';
  updateReplayReviewControls();
  elements.replayDialog.showModal();
  try {
    const games = await backend().ListReplayGames();
    if (request !== replayRequest || !elements.replayDialog.open) return;
    elements.replayGame.replaceChildren(...games.map((game) => {
      const option = document.createElement('option');
      option.value = game.game_id;
      option.textContent = `${game.story_title || game.story_id} — ${game.game_id}`;
      return option;
    }));
    if (!games.length) {
      replay.loading = false;
      updateReplayReviewControls();
      elements.replayMessage.textContent = 'No saved games are available.';
      return;
    }
    if (games.some((game) => game.game_id === selectedReplayGameID)) elements.replayGame.value = selectedReplayGameID;
    await beginReplayReview();
  } catch (error) {
    if (request === replayRequest) {
      replay.loading = false;
      updateReplayReviewControls();
      elements.replayMessage.textContent = String(error?.message || error);
    }
  }
});
elements.replayGame.addEventListener('change', beginReplayReview);
elements.closeReplay.addEventListener('click', () => elements.replayDialog.close());
elements.replayDialog.addEventListener('cancel', (event) => {
  if (replay.exporting) {
    event.preventDefault();
    backend().CancelReplayExport();
  }
});
elements.replayDialog.addEventListener('close', () => {
  replayRequest++;
  if (replaySession) backend().CloseReplayReview(replaySession);
  replaySession = 0;
  elements.replayAudio.replaceChildren();
});
elements.previousReplayStep.addEventListener('click', () => showReplayStep(replay.index - 1));
elements.nextReplayStep.addEventListener('click', () => showReplayStep(replay.index + 1, true));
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
    const outputPath = await backend().ExportReplay(replaySession, replaySettings());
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
