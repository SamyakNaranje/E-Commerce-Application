'use strict';

const orderPush = (() => {
  const workerPath = '/order-push-sw.js';
  const endpoint = '/api/notifications/push';
  const disabledKey = 'beauty-hub-order-push-disabled';
  const supported = () => window.isSecureContext && 'Notification' in window &&
    'serviceWorker' in navigator && 'PushManager' in window;
  const disabled = () => {
    try { return localStorage.getItem(disabledKey) === '1'; } catch { return false; }
  };
  function rememberDisabled(value) {
    try {
      if (value) localStorage.setItem(disabledKey,'1');
      else localStorage.removeItem(disabledKey);
    } catch {}
  }

  async function request(path, method='GET', body) {
    const response=await fetch(path,{
      method,credentials:'same-origin',cache:'no-store',signal:AbortSignal.timeout(6000),
      headers:body?{'Content-Type':'application/json'}:{},
      body:body?JSON.stringify(body):undefined
    });
    if(!response.ok){
      const error=await response.json().catch(()=>null);
      throw Error(error?.error||'Could not update browser notifications.');
    }
    if(response.status!==204)return response.json();
  }

  function keyBytes(key) {
    const encoded=key.replace(/-/g,'+').replace(/_/g,'/');
    return Uint8Array.from(atob(encoded.padEnd(Math.ceil(encoded.length/4)*4,'=')),char=>char.charCodeAt(0));
  }

  async function ask() {
    if(!supported())throw Error('Browser notifications are unavailable here. On iPhone, open Beauty Hub from the Home Screen.');
    if(Notification.permission==='denied')throw Error('Allow notifications in your browser settings, then try again.');
    if(Notification.permission!=='granted' && await Notification.requestPermission()!=='granted')return false;
    rememberDisabled(false);
    return true;
  }

  let connection;
  function sync() {
    if(!supported() || disabled() || Notification.permission!=='granted')return Promise.resolve(false);
    if(connection)return connection;
    connection=(async()=>{
      const {public_key}=await request(endpoint+'/key');
      await navigator.serviceWorker.register(workerPath);
      const registration=await navigator.serviceWorker.ready;
      const key=keyBytes(public_key);
      let subscription=await registration.pushManager.getSubscription();
      if(subscription?.options.applicationServerKey){
        const current=new Uint8Array(subscription.options.applicationServerKey);
        if(current.length!==key.length || !current.every((value,index)=>value===key[index])){
          await subscription.unsubscribe();
          subscription=null;
        }
      }
      if(!subscription)subscription=await registration.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:key});
      await request(endpoint,'PUT',subscription.toJSON());
      return true;
    })().finally(()=>{connection=null});
    return connection;
  }

  async function disconnect(optOut=false) {
    if(optOut)rememberDisabled(true);
    if(!supported())return;
    if(connection)await connection.catch(()=>{});
    const registration=await navigator.serviceWorker.getRegistration(workerPath);
    const subscription=await registration?.pushManager.getSubscription();
    if(!subscription)return;
    try {
      await request(endpoint,'DELETE',{endpoint:subscription.endpoint});
    } finally {
      await subscription.unsubscribe();
    }
  }

  return {ask,sync,disconnect};
})();
