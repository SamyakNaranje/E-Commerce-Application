'use strict';
const $=id=>document.getElementById(id), panel=$('panel');
let user;
if (new URLSearchParams(location.search).get('reason') === 'password-changed') {
  $('message').textContent='Password updated. Sign in with your new password.';
  history.replaceState(null,'',location.pathname);
}
if (new URLSearchParams(location.search).get('reason') === 'inactive') {
  $('message').textContent = 'Due to inactivity, you have been logged out.';
  history.replaceState(null,'',location.pathname);
}

const resumeCheckout = new URLSearchParams(location.search).get('next') === 'checkout';
const orderQuery = new URLSearchParams(location.search).get('order') || '';
const linkedOrder = /^[1-9][0-9]{0,19}$/.test(orderQuery) ? orderQuery : '';
const linkedOrderPath = linkedOrder ? '/account?view=orders&order='+linkedOrder : '';
function switchAuthForm(signup) {
  $('recovery-pane').hidden=true;
  $('login-pane').hidden = signup;
  $('signup-pane').hidden = !signup;
  clearLoginFeedback();
  $(signup ? (registerPhone.validity.valid?'register-name':'register-phone') : 'login-email').focus();
}
const registerPhone=$('register-phone');
const registerMobileError=$('register-mobile-error');
$('register').addEventListener('invalid',event=>{
  if(registerPhone.validity.valid)return;
  event.preventDefault();
  registerMobileError.textContent=registerPhone.value?'Enter a valid 10-digit mobile number.':'Enter your mobile number.';
  registerMobileError.hidden=false;
  registerPhone.setAttribute('aria-invalid','true');
  registerPhone.focus();
},true);
registerPhone.addEventListener('input',()=>{
  registerMobileError.hidden=true;
  registerPhone.removeAttribute('aria-invalid');
});
$('show-signup').onclick = () => switchAuthForm(true);
$('show-login').onclick = () => switchAuthForm(false);
const resetToken=new URLSearchParams(location.hash.slice(1)).get('reset');
function showRecovery(confirming) {
  $('login-pane').hidden=true;
  $('signup-pane').hidden=true;
  $('recovery-pane').hidden=false;
  $('request-reset').hidden=confirming;
  $('confirm-reset').hidden=!confirming;
  $('recovery-status').textContent='';
  $(confirming?'reset-password':'recovery-contact').focus();
}
$('show-recovery').onclick=()=>showRecovery(false);
$('recovery-back').onclick=()=>switchAuthForm(false);
if(/[0-9a-f]{64}/.test(resetToken||'') && resetToken.length===64) {
  history.replaceState(null,'',location.pathname+location.search);
  $('auth').hidden=false;
  showRecovery(true);
}
for(const [id,route] of [['request-reset','request'],['confirm-reset','reset']]) {
  $(id).onsubmit=async event=>{
    event.preventDefault();
    const form=event.currentTarget;
    const submit=form.querySelector('button[type=submit]');
    const status=$('recovery-status');
    const data=Object.fromEntries(new FormData(form));
    submit.disabled=true;
    status.textContent='';
    try {
      if(route==='reset') {
        await api('/auth/password/reset','POST',{...data,token:resetToken});
        location.replace('/login?reason=password-changed');
      } else {
        const result=await api('/auth/password/request','POST',data);
        status.textContent=result.message;
      }
    } catch(error) {status.textContent=error.message;}
    finally {submit.disabled=false;}
  };
}
if (resumeCheckout) {
  $('auth').querySelector('h2').textContent = 'Sign in or create an account to checkout';

}
function el(tag,text,parent=panel){const n=document.createElement(tag);n.textContent=text;parent.append(n);return n}
function btn(text,fn,parent=panel){const b=el('button',text,parent);b.type='button';b.onclick=()=>run(fn);return b}
function appendDeliveryMap(order,parent) {
  const pinned=Number.isFinite(order.delivery_latitude) && Number.isFinite(order.delivery_longitude);
  const destination=pinned?order.delivery_latitude+','+order.delivery_longitude:order.delivery_map_address;
  if(!destination)return;
  const map=el('a','Get directions in Google Maps',el('p','',parent));
  map.href='https://www.google.com/maps/dir/?'+new URLSearchParams({api:'1',destination,travelmode:'driving',dir_action:'navigate'});
  map.target='_blank';
  map.rel='noopener noreferrer';
}
async function api(path, method='GET', body) {
  const response = await fetch('/api'+path, {method, credentials:'same-origin',
    headers:body?{'Content-Type':'application/json'}:{}, body:body?JSON.stringify(body):undefined});
  sessionTracker.observe(response);
  if (response.status===204) return;
  const payload = await response.text();
  if (response.ok && !payload.trim()) return;
  const isJSON=response.headers.get('Content-Type')?.includes('application/json');
  const data = payload.trim() && (response.ok || isJSON) ? JSON.parse(payload) : {};
  if (!response.ok) {
    if (data.code==='session_inactive') {
      if (path==='/auth/me') $('message').textContent=data.error;
      else location.replace('/login?reason=inactive');
    }
    const error = Error(data.error || 'Request failed');
    error.status = response.status;
    error.code = data.code;
    error.retryAfter = data.retry_after;
    throw error;
  }
  return data;
}
async function run(fn){try{$('message').textContent='';await fn()}catch(e){$('message').textContent=e.message}}
let panelAnimation;
function clear(title, activeSection) {
  panelAnimation?.cancel();
  panel.replaceChildren();
  el('h2',title);
  if(!window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    panelAnimation=panel.animate([{opacity:.75,translate:'0 4px'},{opacity:1,translate:'none'}],
      {duration:220,easing:'cubic-bezier(.22,.75,.25,1)'});
  }
  const section = activeSection ?? (title === 'Products' ? 'Shop' : title);
  const menu = $('app').querySelector('.account-menu');
  if (!menu) return;
  const buttons = [...menu.querySelectorAll('button')];
  const selected = buttons.find(button => (button.dataset.section || button.textContent) === section);
  if (!selected) return;
  for (const button of buttons) {
    if (button === selected) button.setAttribute('aria-current','true');
    else button.removeAttribute('aria-current');
  }
}
function show(data,parent=panel){displayDetails(data,parent)}
function money(p){return '₹'+(p/100).toFixed(2)}
function passwordChecklist(input) {
  Object.assign(input,{minLength:6,maxLength:15,pattern:'(?=.*[A-Z])(?=.*[a-z])(?=.*[0-9])(?=.*[@#$%&!])[A-Za-z0-9@#$%&!]{6,15}'});
  const rules=[
    ['6–15 characters',value=>value.length>=6 && value.length<=15],
    ['Uppercase A–Z',value=>/[A-Z]/.test(value)],
    ['Lowercase a–z',value=>/[a-z]/.test(value)],
    ['Number 0–9',value=>/[0-9]/.test(value)],
    ['Symbol @ # $ % & !',value=>/[@#$%&!]/.test(value)],
    ['Allowed characters only, no spaces',value=>/^[A-Za-z0-9@#$%&!]+$/.test(value)],
  ];
  const list=document.createElement('ul');
  list.className='password-checklist';
  list.setAttribute('aria-label','Password requirements');
  (input.closest('label')||input).after(list);
  const items=rules.map(()=>el('li','',list));
  function update(){
    rules.forEach(([label,check],i)=>{
      const ok=check(input.value);
      items[i].classList.toggle('met',ok);
      items[i].textContent=(ok?'✓ ':'● ')+label;
    });
  }
  input.addEventListener('input',update);
  input.addEventListener('change',update);
  input.form.addEventListener('reset',()=>queueMicrotask(update));
  update();
}
for(const id of ['register-password','reset-password'])passwordChecklist($(id));

function form(fields,submit,parent=panel){const f=el('form','',parent);for(const [name,type] of fields){const i=el('input','',f);i.name=name;i.type=type;i.placeholder=name;i.required=true;if(type==='number')i.step='any';if(type==='tel')Object.assign(i,{inputMode:'numeric',pattern:'[0-9]{10}',minLength:10,maxLength:10,autocomplete:'tel-national'})}el('button','Submit',f);f.onsubmit=e=>{e.preventDefault();run(()=>submit(Object.fromEntries(new FormData(f))))};return f}
async function cart(){clear('Cart');const d=await api('/cart');for(const x of d.items){const a=el('article',x.product.name+' — '+money(x.subtotal_paise)+(x.available?'':' (Unavailable)'));btn('−',async()=>{await api('/cart/'+x.product.id,x.quantity===1?'DELETE':'PUT',x.quantity===1?undefined:{quantity:x.quantity-1});await cart()},a);el('span',' '+x.quantity+' ',a);btn('+',async()=>{await api('/cart/'+x.product.id+'/increment','POST',{quantity:1});await cart()},a);btn('Remove',async()=>{await api('/cart/'+x.product.id,'DELETE');await cart()},a)}el('h3','Available total: '+money(d.available_total_paise));btn('Checkout',checkout)}
function checkout(){location.assign('/?checkout=1')}
async function payment(id,back=orders) {
  clear('Payment','My Orders');
  const view=el('div','');
  const detail=await api('/orders/'+id+'/payment');
  if(!view.isConnected)return;
  btn(back===notifications?'Back to notifications':'Back to orders',()=>back(),view);
  if(detail.payment.Method==='upi'||detail.payment.gateway==='razorpay'){
    const path='/orders/'+id+'/payment';
    await showUPIPaymentStatus(el('div','',view),()=>api(path),reference=>api(path+'/reference','POST',{reference}),razorpayPaymentActions(api,path));
  } else {
    el('p',detail.payment.Method.toUpperCase()+' · '+orderStatusLabel(detail.payment.Status)+' · '+money(detail.payment.AmountPaise),view);
  }
}
function invoiceExportLinks(path, parent) {
  const download=el('a','Download invoice PDF',parent);
  const printable=el('a','Print invoice',parent);
  download.href=path;
  printable.href=path+'?format=print';
  printable.target='_blank';
  printable.rel='noopener';
  return {download,printable};
}

function orderInvoiceLinks(order, parent) {
  const downloads=el('div','',parent);
  downloads.className='invoice-links';
  if(order.Status==='cancelled'){
    const showUnavailable=()=>$('invoice-unavailable-dialog').showModal();
    for(const label of ['Download invoice','Print invoice','Edit invoice design'])btn(label,showUnavailable,downloads);
    return;
  }
  invoiceExportLinks('/api/orders/'+order.id+'/invoice',downloads);
  btn('Edit invoice design',()=>editInvoiceDesign(order.id),downloads);
}

function invoiceForeground(hex) {
  const channels=hex.slice(1).match(/../g).map(pair=>parseInt(pair,16)/255);
  const [red,green,blue]=channels.map(level=>level<=.04045?level/12.92:((level+.055)/1.055)**2.4);
  return .2126*red+.7152*green+.0722*blue<.179?'#fff':'#000';
}

function showInvoiceSummary(doc,parent) {
  if(doc)renderBeautyInvoice(doc,el('section','',parent));
}

async function editInvoiceDesign(id) {
  clear('Invoice design','My Orders');
  const view=el('div','');
  btn('Back to order',()=>orderDetails(id),view);
  const path='/orders/'+id+'/invoice';
  const data=await api(path+'?format=design');
  if(!view.isConnected)return;
  const editor=el('div','',view);
  editor.className='invoice-design';
  const controls=el('div','',editor);
  controls.className='invoice-design-controls';
  function colorPicker(label, value) {
    const input=el('input','',el('label',label,controls));
    input.type='color';
    input.value=value;
    return input;
  }
  const header=colorPicker('Header color',data.header_color);
  const table=colorPicker('Accent color',data.table_color);
  btn('Restore original colors',()=>{
    header.value=data.header_color;
    table.value=data.table_color;
    refresh();
  },controls);
  const actions=el('div','',controls);
  actions.className='invoice-links';
  const {download,printable}=invoiceExportLinks('/api'+path,actions);
  const preview=el('div','',editor);
  el('p','Design preview',preview).className='invoice-preview-label';
  const paper=el('article','',preview);
  paper.className='invoice-preview';
  renderBeautyInvoice(data.invoice,paper);

  function refresh() {
    const colors=new URLSearchParams({header_color:header.value,table_color:table.value});
    download.href='/api'+path+'?'+colors;
    printable.href='/api'+path+'?format=print&'+colors;
    paper.style.setProperty('--invoice-header',header.value);
    paper.style.setProperty('--invoice-column-text',header.value===data.header_color?'white':invoiceForeground(header.value));
    paper.style.setProperty('--invoice-header-text',invoiceForeground(header.value));
    paper.style.setProperty('--invoice-table',table.value);
    paper.style.setProperty('--invoice-table-text',table.value===data.table_color?'#762941':invoiceForeground(table.value));
  }
  header.oninput=refresh;
  table.oninput=refresh;
  refresh();
}

function deliveryCodeCard(order, parent, cards) {
  if (order.Fulfillment!=='delivery' || !['pending','confirmed','packed','shipped'].includes(order.Status)) return;
  const title=parent.firstElementChild;
  const header=el('div','',parent);
  header.className='order-delivery-header';
  parent.prepend(header);
  header.append(title);
  const region=el('div','',header);
  region.className='delivery-otp';
  region.hidden=true;
  region.setAttribute('role','status');
  cards.set(order.id,region);
}

async function watchDeliveryCodes(view, cards) {
  if (!cards.size || !view.isConnected) return;
  try {
    if (document.hidden) return;
    const data=await api('/orders/delivery-codes');
    if (!view.isConnected) return;
    const active=new Map(data.items.map(challenge=>[challenge.order_id,challenge]));
    for (const [id, region] of cards) {
      const challenge=active.get(id);
      if(!challenge) {
        region.replaceChildren();
        region.hidden=true;
        continue;
      }
      if(region.dataset.challenge!==challenge.code || region.hidden) {
        region.replaceChildren();
        el('span','Delivery OTP',region);
        el('strong',challenge.code,region);
        region.dataset.challenge=challenge.code;
        region.hidden=false;
      }
    }
  } catch {
    for (const region of cards.values()) {
      region.replaceChildren();
      region.hidden=true;
    }
  } finally {
    if (view.isConnected) setTimeout(()=>watchDeliveryCodes(view,cards),5000);
  }
}

async function orderDetails(id,back=orders) {
  clear('Order #'+id,back===notifications?'Notifications':'My Orders');
  const view=el('div','');
  const [detail,shipment]=await Promise.all([api('/orders/'+id),api('/orders/'+id+'/shipment')]);
  if(!view.isConnected) return;
  if(['awaiting_payment','payment_expired'].includes(detail.order.Status))return payment(id,back);
  btn('Back to orders',()=>orders(),view);
  const summary=orderSummary(detail.order,view);
  const codes=new Map();
  if(detail.delivery_otp_enabled)deliveryCodeCard(detail.order,summary,codes);
  void watchDeliveryCodes(view,codes);
  if(detail.order.Fulfillment==='delivery') {
    el('h3','Delivery address',view);
    el('p',detail.order.DeliveryAddress,view);
  }
  if(shipment.shipment) {
    el('h3','Shipment',view);
    displayDetails(shipment.shipment,view);
  }
  if(detail.history.length) {
    el('h3','Order updates',view);
    const times=el('ol','',view);
    for(const event of detail.history) {
      el('li',orderStatusLabel(event.ToStatus,detail.order.Fulfillment)+' · '+new Date(event.created_at).toLocaleString('en-IN'),times);
    }
  }
  orderInvoiceLinks(detail.order,view);
  showInvoiceSummary(detail.invoice,view);
}

async function orders(page=1) {
  clear('My Orders');
  const view=el('div','');
  const data=await api('/orders?page='+page);
  if(!view.isConnected)return;
  const reservations=data.payment_reservations || [];
  if(reservations.length) {
    el('h3','Payment checkouts',view);
    for(const order of reservations) {
      const row=orderSummary(order,view);
      btn(order.Status==='payment_expired'?'View payment':'Complete payment',()=>payment(order.id),row);
      if(order.can_cancel)btn('Cancel checkout',async()=>{
        if(confirm('Cancel this checkout?')){
          await api('/orders/'+order.id+'/cancel','POST');
          await orders(page);
        }
      },row);
    }
  }
  if(!data.items.length)el('p','No placed orders yet.',view);
  const codes=new Map();
  for(const order of data.items) {
    const row=orderSummary(order,view);
    if(data.delivery_otp_enabled)deliveryCodeCard(order,row,codes);
    btn('Details',()=>orderDetails(order.id),row);
    btn('Payment',()=>payment(order.id),row);
    if(order.can_invoice || order.Status==='cancelled')orderInvoiceLinks(order,row);
    if(order.can_cancel) btn('Cancel',async()=>{
      if(confirm('Cancel order?')){
        await api('/orders/'+order.id+'/cancel','POST');
        await orders(page);
      }
    },row);
  }
  void watchDeliveryCodes(view,codes);
  const nav=el('div','',view);
  nav.className='page-controls';
  btn('Previous',()=>orders(page-1),nav).disabled=page<=1;
  el('span','Page '+page,nav);
  btn('Next',()=>orders(page+1),nav).disabled=page*20>=data.total;
}

function updateNotificationCount(count) {
  const badge=$('account-notification-count');
  if(!badge)return;
  badge.dataset.loaded='true';
  badge.textContent=count?String(count):'';
  badge.hidden=!count;
}

function notifyStorefrontCountChanged() {
  try { localStorage.setItem('beauty-hub-notification-update',String(Date.now())); } catch {}
}

async function notifications() {
  clear('Notifications');
  const view=el('div','');
  const data=await api('/notifications');
  if(!view.isConnected)return;
  updateNotificationCount(data.unread);
  let pushEnabled=false;
  const pushControl=btn('Allow browser notifications',async()=>{
    if(pushEnabled){
      await orderPush.disconnect(true);
      pushEnabled=false;
    }else{
      pushEnabled=await orderPush.ask() && await orderPush.sync();
    }
    pushControl.textContent=pushEnabled?'Turn off browser notifications':'Allow browser notifications';
  },view);
  void orderPush.sync().then(enabled=>{
    if(!pushControl.isConnected)return;
    pushEnabled=enabled;
    pushControl.textContent=enabled?'Turn off browser notifications':'Allow browser notifications';
  }).catch(()=>{});
  if(!data.items.length){el('p','No notifications yet.',view);return;}
  const markAll=btn('Mark all as read',async()=>{
    await api('/notifications/read','POST');
    notifyStorefrontCountChanged();
    if(view.isConnected)await notifications();
  },view);
  markAll.hidden=!data.unread;
  const list=el('div','',view);
  list.className='notification-list';
  for(const notice of data.items) {
    const details=el('div','',list);
    details.className='notification-details';
    details.id='notification-'+notice.id;
    details.hidden=true;
    const opensDeliveryOrder=notice.kind==='delivery_otp' && notice.order_id;
    const row=btn('',async()=>{
      if(opensDeliveryOrder) {
        if(!notice.read_at)await markNoticeRead().catch(()=>{});
        return orderDetails(notice.order_id,notifications);
      }
      details.hidden=!details.hidden;
      row.setAttribute('aria-expanded',String(!details.hidden));
      if(details.hidden || notice.read_at)return;
      try {
        await markNoticeRead();
      } catch(error) {
        details.hidden=true;
        row.setAttribute('aria-expanded','false');
        throw error;
      }
    },list);
    list.insertBefore(row,details);
    row.className='notification-row';
    if(!opensDeliveryOrder) {
      row.setAttribute('aria-controls',details.id);
      row.setAttribute('aria-expanded','false');
    }
    async function markNoticeRead(){
      const result=await api('/notifications/'+notice.id+'/read','POST');
      notice.read_at=true;
      setReadStyle();
      updateNotificationCount(result.unread);
      markAll.hidden=!result.unread;
      notifyStorefrontCountChanged();
    }
    el('span',notice.message,row).className='notification-preview';
    const time=el('time',new Date(notice.created_at).toLocaleString('en-IN'),row);
    time.dateTime=notice.created_at;
    const eye=el('span','',row);
    eye.className='notification-eye';
    eye.setAttribute('aria-hidden','true');
    function setReadStyle(){
      row.classList.toggle('is-unread',!notice.read_at);
      const state=notice.read_at?'Seen':'Unseen';
      eye.title=state;
      row.setAttribute('aria-label',notice.message+' · '+state+' · '+time.textContent);
    }
    setReadStyle();
    el('p',notice.message,details);
    if(notice.order_id)btn('View order',()=>orderDetails(notice.order_id,notifications),details);
  }
}
async function addresses(){clear('Addresses');form([['recipient','text'],['phone','tel'],['line','text'],['city','text'],['postal_code','text']],async v=>{await api('/addresses','POST',v);await addresses()});for(const a of await api('/addresses')){const row=el('article',a.Recipient+' — '+a.Line+' '+a.PostalCode+' (#'+a.id+')');btn('Edit',()=>{const f=form([['recipient','text'],['phone','tel'],['line','text'],['city','text'],['postal_code','text']],async v=>{await api('/addresses/'+a.id,'PUT',v);await addresses()},row);for(const [k,v] of Object.entries({recipient:a.Recipient,phone:a.Phone,line:a.Line,city:a.City,postal_code:a.PostalCode}))f.elements[k].value=v},row);btn('Delete',async()=>{await api('/addresses/'+a.id,'DELETE');await addresses()},row)}}
async function wishlist() {
  clear('My Wishlist');
  const content = el('div','');
  const saved = await api('/wishlist');
  if (!content.isConnected) return;
  if (!saved.length) {
    el('p','Your wishlist is empty. Use the heart on a product to save it here.',content);
    const link=el('a','Browse products',content);
    link.href='/';
    return;
  }
  el('p',saved.length+' saved '+(saved.length===1?'product':'products'),content);
  const grid=el('div','',content);
  grid.className='grid wishlist-products';
  for (const entry of saved) {
    const product=entry.Product;
    const card=el('article','',grid);
    el('h3',product.name,card);
    if(product.category?.name)el('p',product.category.name,card);
    el('strong',money(product.price_paise),card);
    if(product.description)el('p',product.description,card);
    if(!product.active)el('p','Currently unavailable',card);
    btn('Remove from wishlist',async()=>{
      await api('/wishlist/'+entry.ProductID,'DELETE');
      if(content.isConnected)await wishlist();
    },card).setAttribute('aria-label','Remove '+product.name+' from wishlist');
  }
}
async function report(title,path){await recordList(title,path)}
function updateAccountGreeting() {
  const heading=document.querySelector('.account-header h1');
  const name=user.name?.trim();
  heading.textContent=name?'Hello, '+name+'!':'Hello!';
  heading.classList.add('account-greeting');
}
async function init() {
  try { user = await api('/auth/me'); }
  catch (error) {
    if (error.status !== 401) throw error;
    if (location.pathname !== '/login') {
      const signIn=new URL('/login',location.origin);
      if(error.code==='session_inactive')signIn.searchParams.set('reason','inactive');
      if(linkedOrder)signIn.searchParams.set('order',linkedOrder);
      location.replace(signIn.href);
      return;
    }
    $('auth').hidden=false;
    $('app').hidden=true;
    return;
  }
  const isAdmin = user.role === 'admin';
  const isExecutive = user.role === 'delivery_executive';
  const isCustomer = !isAdmin && !isExecutive;
  const home = isAdmin ? '/admin' : isExecutive ? '/delivery-executive' : '/account';
  document.querySelector('.account-header a').hidden=isAdmin || isExecutive;
  if(isCustomer && location.pathname==='/account'){updateAccountGreeting();void orderPush.sync().catch(()=>{});}
  if (isCustomer && resumeCheckout) {
    location.replace('/?checkout=1');
    return;
  }
  if (isCustomer && location.pathname === '/login') {
    location.replace(linkedOrderPath||'/');
    return;
  }
  if (location.pathname !== home) {
    location.replace(home);
    return;
  }
$('auth').hidden=true;$('app').hidden=false;const n=$('nav');n.replaceChildren();$('app').classList.add('account-layout');n.classList.add('account-menu');n.setAttribute('aria-label',isAdmin?'Admin navigation':isExecutive?'Delivery executive navigation':'My Account navigation');if(isCustomer)for(const [label,fn] of [['My Account',profile],['Cart',cart],['My Wishlist',wishlist],['Addresses',addresses],['My Orders',orders],['Notifications',notifications],['Refunds',()=>report('Refunds','/refunds')]]){const item=btn(label,fn,n);if(label==='Notifications'){item.dataset.section=label;const count=el('span','',item);count.id='account-notification-count';count.className='notification-count';count.hidden=true;api('/notifications?count_only=true').then(data=>{if(!count.dataset.loaded)updateNotificationCount(data.unread)}).catch(()=>{});}}if(isAdmin){for(const [label,path] of [['Dashboard','/admin/dashboard'],['Inventory','/admin/inventory'],['Admin orders','/admin/orders'],['Payments','/admin/payments'],['Customers','/admin/customers'],['Sales','/admin/reports/sales'],['Admin refunds','/admin/refunds'],['Admin reviews','/admin/reviews'],['Delivery areas','/admin/delivery-areas'],['Coupons','/admin/coupons']])btn(label,()=>label==='Dashboard'?dashboardView():label==='Inventory'?inventoryMenu():report(label,path),n);btn('Delivery executives',deliveryExecutiveAdmin,n);btn('Manage shop',adminActions,n);const a=el('a','Orders CSV',n);a.href='/api/admin/reports/orders.csv'}if(isExecutive)btn('Open delivery orders',executiveOrders,n);if(!isCustomer)btn('Change password',changePassword,n);btn('Logout',async()=>{await sessionTracker.clear();if(isCustomer)await orderPush.disconnect().catch(()=>{});await api('/auth/logout','POST');location.replace('/login')},n);if(isAdmin && new URLSearchParams(location.search).get('view')==='delivery-executives')await deliveryExecutiveAdmin();else if(isAdmin)await dashboardView();else if(isExecutive)await executiveOrders();else {const view=new URLSearchParams(location.search).get("view");if(view==="orders"){if(linkedOrder)await orderDetails(linkedOrder);else await orders();}else if(view==="notifications")await notifications();else await profile()}}
function executiveHandover(card, order, route, refresh) {
  let challenge=order.delivery_code || {};
  let countdown;
  let verifying=false;
  const request=btn('Request OTP for handover',async()=>{
    request.disabled=true;
    try {
      challenge=await api(route+'/handover-code','PUT');
      updateStatus();
      if(!otpForm.hidden)code.focus();
    } finally {
      request.disabled=false;
    }
  },card);
  const otpForm=el('form','',card);
  otpForm.className='handover-form';
  el('p',order.guest_order
    ? 'Ask the customer for the four-digit Delivery OTP sent to their checkout mobile number. It is also available in verified order tracking.'
    : 'Ask the customer for the four-digit Delivery OTP sent by SMS or shown in My Orders.',otpForm);
  const retryMessage=el('p','',otpForm);
  retryMessage.setAttribute('role','status');
  retryMessage.hidden=true;
  const code=el('input','',el('label','Customer delivery OTP',otpForm));
  Object.assign(code,{type:'text',inputMode:'numeric',pattern:'[0-9]{4}',minLength:4,maxLength:4,autocomplete:'off',required:true});
  code.addEventListener('input',()=>{
    code.value=code.value.replace(/[^0-9]/g,'').slice(0,4);
    if(code.value.length===4 && !verify.disabled)otpForm.requestSubmit();
  });
  const verify=el('button','Verify OTP',otpForm);
  verify.type='submit';

  const errorPopup=el('dialog','',card);
  errorPopup.className='handover-error';
  const errorTitle=el('h3','Wrong OTP',errorPopup);
  errorTitle.id='handover-error-'+order.id;
  errorPopup.setAttribute('aria-labelledby',errorTitle.id);
  el('p','Confirm the OTP with the customer and try again.',errorPopup);
  const dismiss=el('form','',errorPopup);
  dismiss.method='dialog';
  el('button','Try again',dismiss);
  const resendDelivery=btn('Resend OTP',async()=>{
    resendDelivery.disabled=true;
    try {
      challenge=await api(route+'/handover-code?resend=1','PUT');
      updateStatus();
      $('message').textContent='Delivery OTP queued for SMS.';
    } finally {
      resendDelivery.disabled=false;
      errorPopup.close();
    }
  },errorPopup);
  errorPopup.addEventListener('close',()=>{if(!otpForm.hidden)code.focus()});

  function updateStatus() {
    clearTimeout(countdown);
    if(!card.isConnected)return;
    const now=Date.now();
    const verified=challenge.requested && Date.parse(challenge.verified_until)>now;
    const seconds=Math.max(0,Math.ceil(((Date.parse(challenge.retry_after)||0)-now)/1000));
    request.hidden=Boolean(challenge.requested);
    otpForm.hidden=!challenge.requested || verified;
    paymentForm.hidden=!verified;
    code.readOnly=verify.disabled=verifying || seconds>0;
    retryMessage.hidden=seconds===0;
    if(seconds>0) {
      const time=Math.floor(seconds/60)+':'+String(seconds%60).padStart(2,'0');
      retryMessage.textContent='Too many attempts. Try the same OTP again in '+time+'.';
    }
    if(verified || seconds>0)countdown=setTimeout(updateStatus,1000);
  }

  const paymentForm=el('form','',card);
  paymentForm.className='handover-form';
  paymentForm.hidden=true;
  const verified=el('p',order.cash_due
    ? 'Customer verified. Collect the cash, then hand over the order.'
    : 'Customer verified. Hand over the order.',paymentForm);
  verified.setAttribute('role','status');
  let cash;
  if(order.cash_due){
    const label=el('label','',paymentForm);
    cash=el('input','',label);
    cash.type='checkbox';
    cash.required=true;
    el('span',' Cash received: '+money(order.amount_paise),label);
  }
  const complete=el('button','Complete handover',paymentForm);
  complete.type='submit';

  otpForm.onsubmit=event=>{
    event.preventDefault();
    if(verify.disabled)return;
    verifying=true;
    updateStatus();
    run(async()=>{
      try {
        challenge=await api(route+'/handover/verify','POST',{code:code.value});
        code.value='';
        updateStatus();
        (cash||complete).focus();
      } catch(error) {
        code.value='';
        if(error.code==='wrong_delivery_otp' || error.code==='delivery_otp_retry') {
          challenge.retry_after=error.retryAfter;
          if(error.code==='wrong_delivery_otp')errorPopup.showModal();
          else code.focus();
        } else {
          code.focus();
          throw error;
        }
      } finally {
        verifying=false;
        updateStatus();
      }
    });
  };
  paymentForm.onsubmit=event=>{
    event.preventDefault();
    if(complete.disabled)return;
    complete.disabled=true;
    run(async()=>{
      try {
        await api(route+'/handover','POST',{cash_received:cash?.checked||false});
        await refresh();
        $('message').textContent='Order handed over.';
      } finally { if(complete.isConnected) complete.disabled=false; }
    });
  };
  updateStatus();
}

async function executiveOrders(page=1, previousView, previousData) {
  if(!previousView)clear('Open delivery orders');
  const view=previousView||el('div','');
  if(!view.isConnected)return;
  if(!previousView)btn('Refresh',()=>executiveOrders(page),view);
  let snapshot=previousData;
  let redirecting=false;
  try {
    if(previousView && document.hidden)return;
    const data=await api('/delivery-executive/orders?page='+page);
    if(!view.isConnected)return;
    if(page>1 && !data.items.length){
      await executiveOrders(Math.max(1,Math.ceil(data.total/10)));
      return;
    }
    snapshot=JSON.stringify(data);
    view.querySelector('.delivery-refresh-error')?.remove();
    const editingHandover=view.querySelector('.handover-form:focus-within,.handover-error[open]') ||
      [...view.querySelectorAll('.handover-form:not([hidden]) input')].some(input=>input.type==='checkbox'?input.checked:input.value!=='');
    if(previousView && (previousData===snapshot || editingHandover)){
      snapshot=previousData;
      return;
    }
    if(previousView){view.replaceChildren();btn('Refresh',()=>executiveOrders(page),view);}
    const openOrders=data.items.filter(order=>['pending','confirmed','packed','shipped'].includes(order.status));
    if(!openOrders.length)el('p','No open delivery orders.',view);
    for(const order of openOrders) {
      const card=el('article','',view);
      el('h3','Order #'+order.id,card);
      el('p',orderStatusLabel(order.status,'delivery'),card);
      if(order.mine && order.delivery_address)el('p',order.delivery_address,card);
      if(order.mine && !order.assignment_pending)appendDeliveryMap(order,card);
      const paid=order.payment_status==='paid';
      let paymentLabel=paid?'✓ Payment done':'Payment '+order.payment_status;
      if(order.mine && order.cash_due) {
        paymentLabel='Payment pending · Cash to collect: '+money(order.amount_paise);
      }
      const paymentState=el('p',paymentLabel,card);
      paymentState.className='delivery-payment-badge'+(paid?' is-paid':'');
      const action=(label,change,question)=>{
        const button=btn(label,async()=>{
          if(question&&!confirm(question))return;
          button.disabled=true;
          try {
            await change();
            if(view.isConnected)await executiveOrders(page);
          } finally {if(button.isConnected)button.disabled=false;}
        },card);
        return button;
      };
      const route='/delivery-executive/orders/'+order.id;
      if(!order.mine){
        if(order.unassigned && order.status==='packed')action('Accept order',()=>api(route+'/accept','PUT'));
        else el('p',order.unassigned?'Awaiting packing':'Assigned to another executive',card);
        continue;
      }
      if(order.status==='packed' && order.assignment_pending){
        const notice=el('p','Admin assigned order #'+order.id+' to you · '+money(order.amount_paise)+'. Please accept this order for delivery.',card);
        notice.className='delivery-payment-badge';
        notice.setAttribute('role','status');
        action('Accept assigned order',()=>api(route+'/accept','PUT'));
      } else if(order.status==='packed')
        action('Mark dispatched',()=>api(route+'/status','PUT',{status:'shipped'}));
      if(order.can_handover) {
        executiveHandover(card,order,route,()=>executiveOrders(page));
      } else if(!('can_handover' in order)) {
        // Compatibility with a previous server during a rolling update.
        if(order.can_mark_payment)
          action('Mark payment done',()=>api(route+'/cash-payment','PUT'),'Confirm receipt of '+money(order.amount_paise)+' in cash?');
        if(order.status==='shipped' && (paid || order.amount_paise===0))
          action('Mark delivered',()=>api(route+'/status','PUT',{status:'delivered'}),'Confirm delivery of order #'+order.id+'?');
      }
    }
    const nav=el('div','',view);
    nav.className='page-controls';
    btn('Previous',()=>executiveOrders(page-1),nav).disabled=page===1;
    el('span','Page '+page,nav);
    btn('Next',()=>executiveOrders(page+1),nav).disabled=page*10>=data.total;
  } catch(error) {
    if(!view.isConnected)return;
    const notice=view.querySelector('.delivery-refresh-error')||el('p','',view);
    notice.className='delivery-refresh-error';
    notice.setAttribute('role','status');
    notice.textContent=error.status===401?'Session expired. Please sign in again.':'Could not refresh orders. Trying again shortly.';
    if(error.status===401 && error.code!=='session_inactive'){
      redirecting=true;
      location.replace('/login');
    }
  } finally {
    if(!redirecting && view.isConnected)setTimeout(()=>executiveOrders(page,view,snapshot),5000);
  }
}

function clearLoginFeedback() {
  $('login-error').textContent='';
  $('login-error').classList.remove('login-error-pulse');
  $('login-email').removeAttribute('aria-invalid');
  $('login-password').removeAttribute('aria-invalid');
}
$('login').addEventListener('input',clearLoginFeedback);
$('login').onsubmit=async event=>{
  event.preventDefault();
  clearLoginFeedback();
  const fields=Object.fromEntries(new FormData(event.currentTarget));
  const submit=event.currentTarget.querySelector('button[type=submit]');
  submit.disabled=true;
  try {
    await api('/auth/login','POST',fields);
    await init();
  } catch(error) {
    const feedback=$('login-error');
    feedback.textContent=error.message;
    feedback.classList.toggle('login-error-pulse',error.code==='invalid_login_identifier');
    if(error.code==='invalid_login_identifier') {
      $('login-email').setAttribute('aria-invalid','true');
    }
  } finally {
    submit.disabled=false;
  }
};
$('signup-allow-push').addEventListener('click',async()=>{
  const feedback=$('signup-push-status');
  feedback.hidden=false;
  try {
    const allowed=await orderPush.ask();
    feedback.textContent=allowed?'Order notifications will turn on after signup.':'Notifications are currently off.';
    $('signup-allow-push').disabled=allowed;
  } catch(error) {
    feedback.textContent=error.message;
  }
});
$('register').onsubmit=event=>{
  event.preventDefault();
  run(async()=>{
    const fields=Object.fromEntries(new FormData(event.target));
    await api('/auth/register','POST',fields);
    await api('/auth/login','POST',{email:fields.email.trim()||fields.phone.trim(),password:fields.password});
    await init();
  });
};
if(location.pathname==='/login' && new URLSearchParams(location.search).get('view')==='track-order') {
  initGuestTracking();
} else if($('confirm-reset').hidden) {
  init().catch(e=>{$('message').textContent=e.message});
}

function initGuestTracking() {
  const requestForm=$('guest-tracking-request'), verifyForm=$('guest-tracking-verify');
  const orderNumber=$('guest-order-number'), phone=$('guest-tracking-phone'), otp=$('guest-tracking-code');
  const trackingContext=$('guest-tracking-context');
  const resend=$('tracking-resend');
  let resendAt=0, resendTimer;
  function updateResend(){
    clearTimeout(resendTimer);
    if(verifyForm.hidden || resend.hidden)return;
    const remaining=Math.max(0,Math.ceil((resendAt-Date.now())/1000));
    resend.disabled=remaining>0 || otp.readOnly;
    resend.textContent=remaining?'Resend OTP in '+remaining+'s':'Resend OTP';
    if(remaining)resendTimer=setTimeout(updateResend,1000);
  }
  const message=$('guest-tracking-status'), result=$('guest-tracking-order'), startOver=$('guest-tracking-start-over');
  let credentials, timer, rendered, trackedOrder, refreshVersion=0;
  $('auth').hidden=false;
  $('login-pane').hidden=$('signup-pane').hidden=$('recovery-pane').hidden=true;
  $('guest-tracking-pane').hidden=false;
  orderNumber.value=/^[1-9][0-9]{0,14}$/.test(linkedOrder)?linkedOrder:'';
  for(const input of [orderNumber,phone,otp]) {
    input.addEventListener('input',()=>{input.value=input.value.replace(/[^0-9]/g,'').slice(0,input.maxLength)});
  }

  function reset() {
    refreshVersion++;
    clearTimeout(timer);
    clearTimeout(resendTimer);
    resend.hidden=true;
    credentials=rendered=trackedOrder=undefined;
    requestForm.hidden=false;
    verifyForm.hidden=startOver.hidden=result.hidden=true;
    result.replaceChildren();
    otp.value='';
    trackingContext.textContent='';
  }

  function render(data) {
    const snapshot=JSON.stringify(data);
    if(snapshot===rendered)return;
    rendered=snapshot;
    result.replaceChildren();
    const {order,payment,shipment,history,notifications,delivery_otp:handover}=data;
    const top=el('div','',result);
    top.className='order-delivery-header';
    const reservation=['awaiting_payment','payment_expired'].includes(order.Status);
    const title=el('h3',(reservation?'Checkout #':'Order #')+order.id,top);
    title.tabIndex=-1;
    if(handover) {
      const code=el('div','',top);
      code.className='delivery-otp';
      code.setAttribute('role','status');
      code.tabIndex=-1;
      el('span','Delivery OTP',code);
      el('strong',handover.code,code);
    }
    el('p',orderStatusLabel(order.Status,order.Fulfillment)+' · '+money(order.TotalPaise),result);
    el('p',(payment.Method!=='cod'?onlinePaymentLabel(payment.Method):order.Fulfillment==='pickup'?'Pay at pickup':'Cash on delivery')+' · '+payment.Status,result);
    if(payment.Method!=='cod' && (reservation || ['pending','submitted','paid'].includes(payment.Status))) {
      const path='/guest/orders/'+order.id+'/payment';
      void showUPIPaymentStatus(el('div','',result),()=>api(path),reference=>api(path+'/reference','POST',{reference}),razorpayPaymentActions(api,path));
    }
    el('p',order.DeliveryAddress,result);
    if(shipment?.tracking_number || shipment?.expected_delivery) {
      el('h4','Shipment',result);
      if(shipment.tracking_number)el('p',[shipment.courier,shipment.tracking_number].filter(Boolean).join(' · '),result);
      if(shipment.expected_delivery)el('p','Expected '+new Date(shipment.expected_delivery).toLocaleString('en-IN'),result);
    }
    el('h4','Items',result);
    const items=el('ul','',result);
    for(const item of order.Items)el('li',item.ProductName+' × '+item.Quantity,items);
    if(order.Status==='delivered') {
      const links=el('div','',result);
      links.className='invoice-links';
      invoiceExportLinks('/api/guest/orders/'+order.id+'/invoice',links);
    }
    showInvoiceSummary(data.invoice,result);
    if(notifications.length) {
      el('h4','Notifications',result);
      const list=el('ul','',result);
      for(const notice of notifications) {
        const row=el('li','',list);
        if(notice.kind==='delivery_otp' && top.querySelector('.delivery-otp')) {
          btn(notice.message,()=>{(top.querySelector('.delivery-otp')||title).focus()},row);
        } else {
          el('span',notice.message,row);
        }
        el('small',' · '+new Date(notice.created_at).toLocaleString('en-IN'),row);
      }
    }
    if(history.length) {
      el('h4','Order history',result);
      const list=el('ol','',result);
      for(const entry of history)el('li',orderStatusLabel(entry.ToStatus,order.Fulfillment)+' · '+new Date(entry.created_at).toLocaleString('en-IN'),list);
    }
  }

  async function refresh(id,initial=false) {
    const version=++refreshVersion;
    clearTimeout(timer);
    try {
      if(!initial && document.hidden)return;
      const data=await api('/guest/orders/'+id);
      if(version!==refreshVersion)return;
      render(data);
      trackedOrder=id;
      requestForm.hidden=verifyForm.hidden=resend.hidden=true;
      result.hidden=startOver.hidden=false;
      message.textContent='';
      if(initial)result.querySelector('h3').focus();
    } catch(error) {
      if(version!==refreshVersion)return;
      if(error.status===401) {
        const wasVisible=!result.hidden;
        reset();
        if(wasVisible)message.textContent='Tracking session expired. Request a new Order Tracking Code to keep tracking.';
      } else {
        message.textContent=error.message;
      }
    } finally {
      if(version===refreshVersion && !result.hidden) timer=setTimeout(()=>refresh(id),5000);
    }
  }

  function editTrackingDetails() {
    reset();
    message.textContent='';
    orderNumber.focus();
  }
  startOver.onclick=editTrackingDetails;
  resend.onclick=()=>{
    if(!resend.disabled && credentials)requestForm.requestSubmit();
  };
  otp.addEventListener('input',()=>{
    if(otp.value.length===4 && !otp.readOnly && credentials)verifyForm.requestSubmit();
  });
  requestForm.onsubmit=async event=>{
    event.preventDefault();
    const submit=requestForm.querySelector('button[type=submit]');
    if(submit.disabled || otp.readOnly)return;
    submit.disabled=otp.readOnly=resend.disabled=startOver.disabled=true;
    message.textContent='';
    const requested={order_id:Number(orderNumber.value),phone:phone.value};
    try {
      const data=await api('/guest/track/request','POST',requested);
      credentials=requested;
      resendAt=Date.now()+300000;
      otp.value='';
      resend.hidden=false;
      trackingContext.textContent='Order #'+requested.order_id+' · Mobile ending in '+requested.phone.slice(-4);
      message.textContent=data.message;
      requestForm.hidden=true;
      verifyForm.hidden=startOver.hidden=false;
      otp.readOnly=false;
      otp.focus();
    } catch(error) {
      message.textContent=error.message;
    } finally {
      submit.disabled=otp.readOnly=startOver.disabled=false;
      updateResend();
    }
  };
  verifyForm.onsubmit=async event=>{
    event.preventDefault();
    const submit=verifyForm.querySelector('button[type=submit]');
    if(!credentials || otp.readOnly || submit.disabled || otp.value.length!==4)return;
    const requested=credentials;
    submit.disabled=startOver.disabled=otp.readOnly=resend.disabled=true;
    message.textContent='';
    try {
      await api('/guest/track/verify','POST',{...requested,code:otp.value});
      otp.value='';
      history.replaceState(null,'','/login?view=track-order&order='+requested.order_id);
      await refresh(requested.order_id,true);
    } catch(error) {
      if(error.status===401) {
        otp.value='';
        otp.readOnly=false;
        message.textContent='Wrong or expired OTP. Try again or use Resend OTP.';
        otp.focus();
      } else {
        message.textContent=error.message;
      }
    } finally {
      submit.disabled=startOver.disabled=otp.readOnly=false;
      updateResend();
    }
  };
  if(orderNumber.value)void refresh(orderNumber.value,true);
  document.addEventListener('visibilitychange',()=>{
    if(!document.hidden && trackedOrder)void refresh(trackedOrder);
  });
}

function adminActions(){clear('Manage shop');
 const staff=el('article','');
 el('h3','Create admin account',staff);
 const createAdmin=form([['name','text'],['email','email'],['password','password']],async values=>{
   await api('/admin/administrators','POST',values);
   createAdmin.reset();
   $('message').textContent='Admin account created.';
 },staff);
 Object.assign(createAdmin.elements.password,{placeholder:'Password',autocomplete:'new-password'});
 passwordChecklist(createAdmin.elements.password);
 createAdmin.querySelector('button').textContent='Create admin account';
 const action=(title,fields,fn)=>{const a=el('article','');el('h3',title,a);form(fields,async v=>{await fn(v);$('message').textContent='Saved successfully'},a)};
 action('Add product image',[['id','number'],['url','url']],v=>api('/admin/products/'+v.id+'/images','POST',{url:v.url}));
 action('Remove product image',[['id','number'],['image','number']],v=>api('/admin/products/'+v.id+'/images/'+v.image,'DELETE'));
 action('Update product',[['id','number'],['name','text'],['sku','text'],['description','text'],['category_id','number'],['price_paise','number']],v=>api('/admin/products/'+v.id,'PUT',{name:v.name,sku:v.sku,description:v.description,category_id:Number(v.category_id),price_paise:Number(v.price_paise)}));
 action('Deactivate product',[['id','number']],v=>api('/admin/products/'+v.id,'DELETE'));
 action('Update category',[['id','number'],['name','text']],v=>api('/admin/categories/'+v.id,'PUT',{name:v.name}));
 action('Shipment',[['id','number'],['courier','text'],['tracking_number','text'],['expected_delivery','datetime-local']],v=>api('/admin/orders/'+v.id+'/shipment','PUT',{courier:v.courier,tracking_number:v.tracking_number,expected_delivery:new Date(v.expected_delivery).toISOString()}));
 action('Disable coupon',[['id','number']],v=>api('/admin/coupons/'+v.id,'DELETE'));
 action('Update delivery area',[['id','number'],['postal_code','text'],['charge_paise','number'],['minimum_order_paise','number'],['free_delivery_above_paise','number'],['active','text']],v=>api('/admin/delivery-areas/'+v.id,'PUT',{postal_code:v.postal_code,charge_paise:Number(v.charge_paise),minimum_order_paise:Number(v.minimum_order_paise),free_delivery_above_paise:Number(v.free_delivery_above_paise),active:v.active==='true'}));
 action('Create category',[['name','text']],v=>api('/admin/categories','POST',v));
 // Product creation is available in Inventory.
 action('Adjust stock',[['id','number'],['delta','number'],['reason','text']],v=>api('/admin/inventory/'+v.id+'/adjust','POST',{delta:Number(v.delta),reason:v.reason}));
 action('Order status',[['id','number'],['status','text']],v=>api('/admin/orders/'+v.id+'/status','PUT',{status:v.status}));
 action('Verify payment',[['id','number'],['decision','text'],['note','text']],v=>api('/admin/orders/'+v.id+'/payment/verify','POST',{decision:v.decision,note:v.note}));
 action('Delivery area',[['postal_code','text'],['charge_paise','number']],v=>api('/admin/delivery-areas','POST',{postal_code:v.postal_code,charge_paise:Number(v.charge_paise),active:true}));
 action('Create coupon',[['code','text'],['discount_percent','number'],['expires_at','datetime-local']],v=>api('/admin/coupons','POST',{code:v.code,discount_percent:Number(v.discount_percent),expires_at:new Date(v.expires_at).toISOString()}));
 action('Review moderation',[['id','number'],['hidden (true or false)','text']],v=>{const x=v['hidden (true or false)'];if(!['true','false'].includes(x))throw Error('Enter true or false');return api('/admin/reviews/'+v.id+'/moderation','PUT',{hidden:x==='true'})});
}

async function dashboardView() {
  clear('Business dashboard','Dashboard');
  const view=el('section','');
  const metrics=await api('/admin/dashboard');
  const legacyQueues=!Number.isFinite(metrics.orders_to_pack);
  await fillOrderQueueCounts(metrics);
  if(!view.isConnected) return;
  const grid=el('div','',view);
  grid.className='grid';
  renderDashboardCards(grid,metrics,legacyQueues);
  async function refreshOrderCounts() {
    if(!view.isConnected)return;
    try {
      if(document.hidden)return;
      const latest=await fillOrderQueueCounts(await api('/admin/dashboard'));
      if(!view.isConnected)return;
      for(const key of ['orders_to_confirm','orders_to_pack','orders','orders_today','pending_orders','pending_payments']){
        const count=grid.querySelector('[data-metric="'+key+'"]');
        if(count && Number.isFinite(latest[key]))count.textContent=String(latest[key]);
      }
    } catch {
      // Keep the last available counts while the next refresh is pending.
    } finally {
      if(view.isConnected)setTimeout(refreshOrderCounts,10000);
    }
  }
  setTimeout(refreshOrderCounts,10000);

  const bestSellers=await api('/admin/reports/best-sellers');
  if(!view.isConnected) return;
  el('h2','Best-selling products',view);
  for(const product of bestSellers) el('article',product.product_name+' — '+product.quantity+' units',view);

  el('h2','Sales history',view);
  for(const days of [7,30,90]) btn(days+' days',async()=>{
    const rows=await api('/admin/reports/sales?days='+days);
    if(!view.isConnected) return;
    view.querySelector('#sales-history')?.remove();
    const history=el('section','',view);
    history.id='sales-history';
    const max=Math.max(1,...rows.map(row=>row.gross_paise));
    for(const row of rows.slice().sort((a,b)=>b.day.localeCompare(a.day))) {
      const line=el('div',row.day+' — '+money(row.gross_paise),history);
      const bar=el('progress','',line);
      bar.max=max;
      bar.value=row.gross_paise;
      bar.style.display='block';
      bar.style.width='100%';
    }
  },view);
}
