'use strict';

self.addEventListener('push',event=>{
  let notification;
  try { notification=event.data?.json(); } catch {}
  if(!notification || typeof notification.body!=='string')return;
  const path=Number.isSafeInteger(notification.order_id) && notification.order_id>0
    ? '/account?view=orders&order='+notification.order_id
    : '/account?view=notifications';
  event.waitUntil(self.registration.showNotification('Beauty Hub',{
    body:notification.body,
    tag:'beauty-hub-order-'+String(notification.id),
    data:{path}
  }));
});

self.addEventListener('notificationclick',event=>{
  event.notification.close();
  const path=event.notification.data?.path;
  const destination=typeof path==='string' && /^\/account\?view=orders&order=[1-9][0-9]{0,19}$/.test(path)
    ? path : '/account?view=notifications';
  const url=new URL(destination,self.location.origin);
  event.waitUntil((async()=>{
    const windows=await self.clients.matchAll({type:'window',includeUncontrolled:true});
    const existing=windows.find(client=>client.url===url.href);
    if(existing)await existing.focus();
    else await self.clients.openWindow(url.href);
  })());
});
