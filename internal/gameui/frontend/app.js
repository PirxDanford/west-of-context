const backend = () => window.go?.gameui?.WailsWindow;

const elements = {
  status: document.querySelector('#statusBadge'),
  statusText: document.querySelector('#statusText'),
  localEndpoint: document.querySelector('#localEndpoint'),
  lanAccess: document.querySelector('#lanAccess'),
  lanDetails: document.querySelector('#lanDetails'),
  copyLocal: document.querySelector('#copyLocal'),
  copyLan: document.querySelector('#copyLan'),
  actionMessage: document.querySelector('#actionMessage'),
  sessionSection: document.querySelector('#sessionSection'),
  gameId: document.querySelector('#gameId'),
  gameVersion: document.querySelector('#gameVersion'),
  storyId: document.querySelector('#storyId'),
  actionCount: document.querySelector('#actionCount'),
  latestOutcome: document.querySelector('#latestOutcome'),
  sceneMedia: document.querySelector('#sceneMedia'),
  sceneImage: document.querySelector('#sceneImage'),
  storyCount: document.querySelector('#storyCount'),
  lastOperation: document.querySelector('#lastOperation'),
  textScale: document.querySelector('#textScale'),
  textScaleValue: document.querySelector('#textScaleValue')
};

let refreshing = false;
let pendingAction = false;
let lastSceneKey = '';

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
    elements.lanAccess.checked = Boolean(data.connection.lanEnabled);
    const lanURLs = data.connection.lanURLs || [];
    elements.lanDetails.textContent = data.connection.lanEnabled
      ? (lanURLs.length ? `LAN endpoint: ${lanURLs.join(', ')}` : 'LAN is enabled, but no private address was found.')
      : 'LAN access is off. Cloud-hosted clients are not supported.';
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

function renderSession(data) {
  if (!data.session) {
    lastSceneKey = '';
    elements.sessionSection.hidden = true;
    elements.latestOutcome.textContent = 'No action result yet.';
    elements.sceneMedia.hidden = true;
    elements.sceneImage.removeAttribute('src');
    return;
  }
  const session = data.session;
  elements.sessionSection.hidden = false;
  elements.gameId.textContent = session.gameId;
  elements.gameVersion.textContent = session.gameVersion;
  elements.storyId.textContent = session.storyId;
  elements.actionCount.textContent = `${session.actionCount} ${session.actionCount === 1 ? 'action' : 'actions'}`;
  const outcome = data.latestOutcome || 'No action result yet.';
  if (elements.latestOutcome.textContent !== outcome) elements.latestOutcome.textContent = outcome;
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
elements.lanAccess.addEventListener('change', async () => {
  if (pendingAction) return;
  const requested = elements.lanAccess.checked;
  if (requested && !window.confirm('LAN connections use unencrypted HTTP. Enable only on a trusted network and never expose this port publicly. Continue?')) {
    elements.lanAccess.checked = false;
    return;
  }
  pendingAction = true;
  try {
    await backend().SetLANAccess(requested);
    showMessage(requested ? 'Authenticated LAN access enabled.' : 'LAN access disabled.');
  } catch {
    showMessage('Could not change LAN access. The previous setting is unchanged.', true);
  } finally {
    pendingAction = false;
    await refresh();
  }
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
setTextScale(localStorage.getItem('west-of-context-text-scale') || elements.textScale.value);
refresh();
setInterval(refresh, 800);
