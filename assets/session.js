'use strict';

if (location.port === '8080' && ['127.0.0.1', 'localhost'].includes(location.hostname)) {
  const destination = new URL(location.href);
  destination.port = '4200';
  location.replace(destination.href);
}

const devRevision = document.querySelector('meta[name="shop-dev-revision"]')?.content;
if (devRevision) {
  (async function watchDevelopmentRevision() {
    try {
      const response = await fetch('/__dev/version', {cache:'no-store'});
      if (response.ok && (await response.text()) !== devRevision) {
        location.reload();
        return;
      }
    } catch {}
    setTimeout(watchDevelopmentRevision, 450);
  })();
}

const sessionTracker = (() => {
  let timer;
  let deadline = 0;
  let lastTouch = 0;
  let pending;
  const loginPage = '/login';

  function observe(response) {
    const nextDeadline = Number(response.headers.get('X-Session-Idle-Until'));
    if (!response.ok || !nextDeadline) return;
    deadline = Math.max(deadline, nextDeadline);
    clearTimeout(timer);
    timer = setTimeout(check, Math.max(250, deadline - Date.now() + 150));
  }

  async function sessionRequest(path, method) {
    const response = await fetch('/api/auth/' + path, {method, credentials:'same-origin', cache:'no-store'});
    if (response.status === 401 && deadline) {
      clearTimeout(timer);
      deadline = 0;
      const result=await response.clone().json().catch(()=>null);
      location.replace(loginPage+(result?.code==='session_inactive'?'?reason=inactive':''));
    } else {
      observe(response);
    }
    return response;
  }

  function check() {
    if (!deadline) return;
    sessionRequest('me','GET').then(response => {
      if (!response.ok && deadline) timer = setTimeout(check,5000);
    }).catch(() => { if (deadline) timer = setTimeout(check,5000); });
  }

  function touch(event) {
    if (!event.isTrusted || !deadline || pending || Date.now() - lastTouch < 15000) return;
    lastTouch = Date.now();
    pending = sessionRequest('activity','POST').catch(() => {}).finally(() => { pending = null; });
  }

  for (const event of ['pointerdown','keydown','input','scroll']) {
    document.addEventListener(event,touch,{capture:true,passive:true});
  }
  return {observe, clear: async () => {
    deadline = 0;
    await pending;
    deadline = 0;
    clearTimeout(timer);
  }};
})();
