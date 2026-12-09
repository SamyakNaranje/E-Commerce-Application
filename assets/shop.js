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
const resumeWishlist = new URLSearchParams(location.search).get('next') === 'wishlist';
function switchAuthForm(signup) {
  $('recovery-pane').hidden=true;
  $('login-pane').hidden = signup;
  $('signup-pane').hidden = !signup;
  clearLoginFeedback();
  $(signup ? 'register-name' : 'login-email').focus();
}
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
} else if (resumeWishlist) {
  $('auth').querySelector('h2').textContent = 'Sign in to save to your wishlist';
}
function el(tag,text,parent=panel){const n=document.createElement(tag);n.textContent=text;parent.append(n);return n}
function btn(text,fn,parent=panel){const b=el('button',text,parent);b.type='button';b.onclick=()=>run(fn);return b}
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
  const section = activeSection ?? (title === 'Products' ? 'Shop' : title === 'Purchase history' ? 'Orders' : title);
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
  const rules=[
    ['Uppercase A–Z',v=>/[A-Z]/.test(v)],
    ['Lowercase a–z',v=>/[a-z]/.test(v)],
    ['Number 0–9',v=>/[0-9]/.test(v)],
    ['Symbol @ # $ % & !',v=>/[@#$%&!]/.test(v)&&!(/[^A-Za-z0-9@#$%&!]/.test(v))],
    ['6–15 characters',v=>v.length>=6&&v.length<=15]
  ];
  input.pattern='(?=.*[A-Z])(?=.*[a-z])(?=.*[0-9])(?=.*[@#$%&!])[A-Za-z0-9@#$%&!]{6,15}';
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

function form(fields,submit,parent=panel){const f=el('form','',parent);for(const [name,type] of fields){const i=el('input','',f);i.name=name;i.type=type;i.placeholder=name;i.required=true;if(type==='number')i.step='any'}el('button','Submit',f);f.onsubmit=e=>{e.preventDefault();run(()=>submit(Object.fromEntries(new FormData(f))))};return f}
async function cart(){clear('Cart');const d=await api('/cart');for(const x of d.items){const a=el('article',x.product.name+' — '+money(x.subtotal_paise)+(x.available?'':' (Unavailable)'));btn('−',async()=>{await api('/cart/'+x.product.id,x.quantity===1?'DELETE':'PUT',x.quantity===1?undefined:{quantity:x.quantity-1});await cart()},a);el('span',' '+x.quantity+' ',a);btn('+',async()=>{await api('/cart/'+x.product.id+'/increment','POST',{quantity:1});await cart()},a);btn('Remove',async()=>{await api('/cart/'+x.product.id,'DELETE');await cart()},a)}el('h3','Available total: '+money(d.available_total_paise));btn('Checkout',checkout)}
function checkout(){location.assign('/?checkout=1')}
async function payment(id) {
  clear('Payment','Orders');
  const view=el('div','');
  const detail=await api('/orders/'+id+'/payment');
  if(!view.isConnected)return;
  btn(back===notifications?'Back to notifications':'Back to orders',()=>back(),view);
  if(detail.payment.Method==='upi'){
    const path='/orders/'+id+'/payment';
    await showUPIPaymentStatus(el('div','',view),()=>api(path),reference=>api(path+'/reference','POST',{reference}));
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

function renderInvoiceDesign(doc, paper) {
  const banner=el('header','',paper);
  el('strong',doc.Seller,banner);
  el('p',doc.Title+' / '+doc.Number,banner);
  const content=el('div','',paper);
  content.className='invoice-preview-content';
  const facts=el('dl','',content);
  facts.className='invoice-preview-facts';
  const fields=[
    ['Order date (IST)',doc.OrderDate],['Payment recorded (IST)',doc.PaidDate],
    ['Payment method',doc.Payment],['Transaction reference',doc.Reference],
    ['Coupon',doc.Coupon],[doc.AddressLabel,doc.Address]
  ];
  for(const [label,value] of fields) {
    if(value) {
      const fact=el('div','',facts);
      el('dt',label,fact);
      el('dd',value,fact);
    }
  }
  const items=el('div','',content);
  items.className='invoice-preview-items';
  const table=el('table','',items);
  const head=el('tr','',el('thead','',table));
  for(const label of ['Item','Qty','Unit (INR)','Total (INR)']) el('th',label,head).scope='col';
  const body=el('tbody','',table);
  for(const item of doc.Items||[]) {
    const row=el('tr','',body);
    for(const field of ['Name','Quantity','UnitPrice','Total']) el('td',item[field],row);
  }
  const totals=el('dl','',content);
  totals.className='invoice-preview-totals';
  for(const total of doc.Totals) {
    const row=el('div','',totals);
    el('dt',total.Label,row);
    el('dd','INR '+total.Value,row);
  }
  el('footer','Thank you for shopping with '+doc.Seller+'.',content);
}

async function editInvoiceDesign(id) {
  clear('Invoice design','Orders');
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
  const table=colorPicker('Table and total color',data.table_color);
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
  renderInvoiceDesign(data.invoice,paper);

  function refresh() {
    const colors=new URLSearchParams({header_color:header.value,table_color:table.value});
    download.href='/api'+path+'?'+colors;
    printable.href='/api'+path+'?format=print&'+colors;
    paper.style.setProperty('--invoice-header',header.value);
    paper.style.setProperty('--invoice-header-text',invoiceForeground(header.value));
    paper.style.setProperty('--invoice-table',table.value);
    paper.style.setProperty('--invoice-table-text',table.value===data.table_color?'#762941':invoiceForeground(table.value));
  }
  header.oninput=refresh;
  table.oninput=refresh;
  refresh();
}

async function orderDetails(id,back=orders) {
  clear('Order #'+id,back===notifications?'Notifications':'Orders');
  const view=el('div','');
  const [detail,shipment]=await Promise.all([api('/orders/'+id),api('/orders/'+id+'/shipment')]);
  if(!view.isConnected) return;
  btn('Back to orders',()=>orders(),view);
  orderSummary(detail.order,view);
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
}

async function orders(page=1) {
  clear('Purchase history');
  const view=el('div','');
  const data=await api('/orders?page='+page);
  if(!view.isConnected)return;
  if(!data.items.length)el('p','No orders yet.',view);
  for(const order of data.items) {
    const row=orderSummary(order,view);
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
    const row=btn('',async()=>{
      details.hidden=!details.hidden;
      row.setAttribute('aria-expanded',String(!details.hidden));
      if(details.hidden || notice.read_at)return;
      try {
        const result=await api('/notifications/'+notice.id+'/read','POST');
        notice.read_at=true;
        setReadStyle();
        updateNotificationCount(result.unread);
        markAll.hidden=!result.unread;
        notifyStorefrontCountChanged();
      } catch(error) {
        details.hidden=true;
        row.setAttribute('aria-expanded','false');
        throw error;
      }
    },list);
    list.insertBefore(row,details);
    row.className='notification-row';
    row.setAttribute('aria-controls',details.id);
    row.setAttribute('aria-expanded','false');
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
      location.replace(error.code === 'session_inactive' ? '/login?reason=inactive' : '/login');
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
  if(isCustomer && location.pathname==='/account') updateAccountGreeting();
  if (isCustomer && resumeCheckout) {
    location.replace('/?checkout=1');
    return;
  }
  if (isCustomer && resumeWishlist) {
    location.replace('/?wishlist=1');
    return;
  }
  if (isCustomer && location.pathname === '/login') {
    location.replace('/');
    return;
  }
  if (location.pathname !== home) {
    location.replace(home);
    return;
  }
$('auth').hidden=true;$('app').hidden=false;const n=$('nav');n.replaceChildren();$('app').classList.add('account-layout');n.classList.add('account-menu');n.setAttribute('aria-label',isAdmin?'Admin navigation':isExecutive?'Delivery executive navigation':'My Account navigation');if(isCustomer)for(const [label,fn] of [['My Account',profile],['Cart',cart],['My Wishlist',wishlist],['Addresses',addresses],['Orders',orders],['Notifications',notifications],['Refunds',()=>report('Refunds','/refunds')]]){const item=btn(label,fn,n);if(label==='Notifications'){item.dataset.section=label;const count=el('span','',item);count.id='account-notification-count';count.className='notification-count';count.hidden=true;api('/notifications?count_only=true').then(data=>{if(!count.dataset.loaded)updateNotificationCount(data.unread)}).catch(()=>{});}}if(isAdmin){for(const [label,path] of [['Dashboard','/admin/dashboard'],['Inventory','/admin/inventory'],['Admin orders','/admin/orders'],['Payments','/admin/payments'],['Customers','/admin/customers'],['Sales','/admin/reports/sales'],['Admin refunds','/admin/refunds'],['Admin reviews','/admin/reviews'],['Delivery areas','/admin/delivery-areas'],['Coupons','/admin/coupons']])btn(label,()=>label==='Dashboard'?dashboardView():label==='Inventory'?inventoryMenu():report(label,path),n);btn('Delivery executives',deliveryExecutiveAdmin,n);btn('Manage shop',adminActions,n);const a=el('a','Orders CSV',n);a.href='/api/admin/reports/orders.csv'}if(isExecutive)btn('Open delivery orders',executiveOrders,n);if(!isCustomer)btn('Change password',changePassword,n);btn('Logout',async()=>{await sessionTracker.clear();await api('/auth/logout','POST');location.replace('/login')},n);if(isAdmin && new URLSearchParams(location.search).get('view')==='delivery-executives')await deliveryExecutiveAdmin();else if(isAdmin)await dashboardView();else if(isExecutive)await executiveOrders();else {const view=new URLSearchParams(location.search).get("view");if(view==="orders")await orders();else if(view==="notifications")await notifications();else await profile()}}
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
    if(data.queue!=='open' && location.origin==='http://127.0.0.1:4200'){
      redirecting=true;
      location.replace('http://127.0.0.1:8080/delivery-executive');
      return;
    }
    if(page>1 && !data.items.length){
      await executiveOrders(Math.max(1,Math.ceil(data.total/10)));
      return;
    }
    snapshot=JSON.stringify(data);
    view.querySelector('.delivery-refresh-error')?.remove();
    if(previousView && previousData===snapshot)return;
    if(previousView){view.replaceChildren();btn('Refresh',()=>executiveOrders(page),view);}
    const openOrders=data.items.filter(order=>['pending','confirmed','packed','shipped'].includes(order.status));
    if(!openOrders.length)el('p','No open delivery orders.',view);
    for(const order of openOrders) {
      const card=el('article','',view);
      el('h3','Order #'+order.id,card);
      el('p',orderStatusLabel(order.status,'delivery'),card);
      if(order.mine && order.delivery_address)el('p',order.delivery_address,card);
      const paid=order.payment_status==='paid';
      let paymentLabel=paid?'✓ Payment done':'Payment '+order.payment_status;
      if(order.mine && order.cash_due) {
        paymentLabel=['shipped','delivered'].includes(order.status)&&!order.can_mark_payment?'Payment pending · Admin review':'Payment pending · Cash to collect: '+money(order.amount_paise);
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
      if(order.can_mark_payment)
        action('Mark payment done',()=>api(route+'/cash-payment','PUT'),'Confirm receipt of '+money(order.amount_paise)+' in cash?');
      else if(paid){
        const done=btn('Payment done',()=>{},card);
        done.className='delivery-payment-done';
        done.disabled=true;
      }
      if(order.status==='shipped'&&(paid||order.amount_paise===0))
        action('Mark delivered',()=>api(route+'/status','PUT',{status:'delivered'}),'Confirm delivery of order #'+order.id+'?');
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
    if(error.code==='account_not_registered'||error.code==='invalid_login_identifier')
      $('login-email').setAttribute('aria-invalid','true');
  } finally {
    submit.disabled=false;
  }
};
$('register').onsubmit=event=>{
  event.preventDefault();
  run(async()=>{
    const fields=Object.fromEntries(new FormData(event.target));
    await api('/auth/register','POST',fields);
    await api('/auth/login','POST',{email:fields.email.trim()||fields.phone.trim(),password:fields.password});
    await init();
  });
};
if($('confirm-reset').hidden) init().catch(e=>{$('message').textContent=e.message});

function adminActions(){clear('Manage shop');
 const staff=el('article','');
 el('h3','Create admin account',staff);
 const createAdmin=form([['name','text'],['email','email'],['password','password']],async values=>{
   await api('/admin/administrators','POST',values);
   createAdmin.reset();
   $('message').textContent='Admin account created.';
 },staff);
 Object.assign(createAdmin.elements.password,{placeholder:'Password (6–15 characters: A–Z, a–z, 0–9, @ # $ % & !)',minLength:6,maxLength:15,pattern:"[A-Za-z0-9@#$%&!]{6,15}",autocomplete:'new-password'});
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
