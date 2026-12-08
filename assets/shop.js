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
  const data = await response.json();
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
  const selected = buttons.find(button => button.textContent === section);
  if (!selected) return;
  for (const button of buttons) {
    if (button === selected) button.setAttribute('aria-current','true');
    else button.removeAttribute('aria-current');
  }
}
function show(data,parent=panel){displayDetails(data,parent)}
function money(p){return '₹'+(p/100).toFixed(2)}
function form(fields,submit,parent=panel){const f=el('form','',parent);for(const [name,type] of fields){const i=el('input','',f);i.name=name;i.type=type;i.placeholder=name;i.required=true;if(type==='number')i.step='any'}el('button','Submit',f);f.onsubmit=e=>{e.preventDefault();run(()=>submit(Object.fromEntries(new FormData(f))))};return f}
let catalogSequence=0,catalogPage=1;
async function catalog(){clear('Products');catalogPage=1;const f=form([['search','text']],()=>catalogSearch(f.elements.search.value));f.id='catalog-filters';const search=f.elements.search;search.required=false;search.maxLength=200;search.placeholder='Search products';const list=el('datalist','',f);list.id='account-suggestions';search.setAttribute('list',list.id);function select(id,options){const s=el('select','',f);s.id=id;s.setAttribute('aria-label',id);for(const [v,t] of options){const o=el('option',t,s);o.value=v}return s}const sel=select('category-filter',[['','All categories']]);for(const cat of await api('/categories')){const opt=el('option',cat.name,sel);opt.value=cat.id}for(const [id,label] of [['min_price','Minimum price (₹)'],['max_price','Maximum price (₹)']]){const i=el('input','',f);i.id=id;i.type='number';i.min='0';i.max='10000000';i.step='0.01';i.placeholder=label;i.setAttribute('aria-label',label)}select('min_rating',[['','Any rating'],['4','4 stars & above'],['3','3 stars & above'],['2','2 stars & above'],['1','1 star & above']]);select('sort',[['newest','Newest'],['price_asc','Price low to high'],['price_desc','Price high to low'],['rating','Highest rated'],['name','Name A–Z']]);select('in_stock',[['','All stock'],['true','In stock only']]);let timer;function schedule(){clearTimeout(timer);catalogSequence++;catalogPage=1;timer=setTimeout(()=>{if(f.isConnected)run(()=>catalogSearch(search.value))},300)}search.oninput=schedule;f.onchange=schedule;f.onsubmit=e=>{e.preventDefault();clearTimeout(timer);catalogPage=1;run(()=>catalogSearch(search.value))};btn('Reset filters',()=>{f.reset();schedule()},f);await catalogSearch('')}
async function catalogSearch(search){const f=$('catalog-filters');if(!f||!f.reportValidity())return;const id=++catalogSequence;const q=new URLSearchParams({search,category_id:$('category-filter').value,page:String(catalogPage)});for(const k of ['min_rating','sort','in_stock'])if($(k).value)q.set(k,$(k).value);const min=$('min_price').value,max=$('max_price').value;if(min&&max&&Number(min)>Number(max))throw Error('Minimum price cannot exceed maximum price');for(const k of ['min_price','max_price'])if($(k).value)q.set(k,String(Math.round(Number($(k).value)*100)));const d=await api('/products?'+q);if(id!==catalogSequence||!f.isConnected)return;panel.querySelector('.grid')?.remove();$('catalog-pager')?.remove();const list=$('account-suggestions');list.replaceChildren();if(search.trim().length>=2)for(const name of [...new Set(d.items.map(p=>p.name))].slice(0,8)){const o=el('option','',list);o.value=name}const pager=el('div','');pager.id='catalog-pager';el('p',d.total+' products • Page '+catalogPage,pager);btn('Previous',()=>{catalogPage--;return catalogSearch(search)},pager).disabled=catalogPage<=1;btn('Next',()=>{catalogPage++;return catalogSearch(search)},pager).disabled=catalogPage*20>=d.total;const grid=el('div','');if(!d.items.length)el('p','No matching products. Try changing your filters.',grid);grid.className='grid';for(const p of d.items){const a=el('article','',grid);el('h3',p.name,a);el('p',p.description,a);el('p',money(p.price_paise),a);btn('Add to cart',async()=>{await api('/cart/'+p.id+'/increment','POST',{quantity:1});$('message').textContent='Added to cart'},a);btn('Details',async()=>{clear(p.name);const d=await api('/products/'+p.id);el('p',d.product.description);el('p',money(d.product.price_paise));el('p',d.available?'In stock':'Out of stock');for(const x of d.images){try{const u=new URL(x.URL,location.origin);if(u.origin===location.origin||u.protocol==='https:'||x.URL.startsWith('data:image/jpeg;base64,')){const img=el('img','');img.src=u.href;img.alt=p.name;img.style.maxWidth='100%'}}catch{}}btn('Reviews',()=>reviews(p.id));btn('Back to shop',catalog)},a);btn('Reviews',()=>reviews(p.id),a);btn('Wishlist',async()=>{await api('/wishlist/'+p.id,'PUT');$('message').textContent='Saved'},a)}}
async function cart(){clear('Cart');const d=await api('/cart');for(const x of d.items){const a=el('article',x.product.name+' — '+money(x.subtotal_paise)+(x.available?'':' (Unavailable)'));btn('−',async()=>{await api('/cart/'+x.product.id,x.quantity===1?'DELETE':'PUT',x.quantity===1?undefined:{quantity:x.quantity-1});await cart()},a);el('span',' '+x.quantity+' ',a);btn('+',async()=>{await api('/cart/'+x.product.id+'/increment','POST',{quantity:1});await cart()},a);btn('Remove',async()=>{await api('/cart/'+x.product.id,'DELETE');await cart()},a)}el('h3','Available total: '+money(d.available_total_paise));btn('Checkout',checkout)}
function checkout(){location.assign('/?checkout=1')}
async function payment(id) {
  clear('Payment','Orders');
  const view=el('div','');
  const detail=await api('/orders/'+id+'/payment');
  if(!view.isConnected)return;
  btn('Back to orders',()=>orders(),view);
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

function orderInvoiceLinks(id, parent) {
  const downloads=el('div','',parent);
  downloads.className='invoice-links';
  invoiceExportLinks('/api/orders/'+id+'/invoice',downloads);
  btn('Edit invoice design',()=>editInvoiceDesign(id),downloads);
}

function invoiceForeground(hex) {
  const channels=hex.slice(1).match(/../g).map(pair=>parseInt(pair,16)/255);
  const [red,green,blue]=channels.map(level=>level<=.04045?level/12.92:((level+.055)/1.055)**2.4);
  return .2126*red+.7152*green+.0722*blue<.179?'#fff':'#000';
}

function renderInvoiceDesign(doc, paper) {
  const banner=el('header','',paper);
  el('strong',doc.Seller,banner);
  el('p','Paid invoice / '+doc.Number,banner);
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

function requestReturn(id, items, parent) {
  if(!items.length) return;
  const editor=el('form','',parent);
  const picker=el('select','',el('label','Product to return',editor));
  picker.name='item';
  picker.required=true;
  const placeholder=el('option','Select an item',picker);
  placeholder.value='';
  for(const item of items) {
    const option=el('option',item.ProductName+' × '+item.Quantity,picker);
    option.value=String(item.id);
  }
  const reason=el('textarea','',el('label','Reason for return',editor));
  reason.name='reason';
  reason.required=true;
  reason.maxLength=500;
  el('button','Request return',editor).type='submit';
  editor.onsubmit=event=>{
    event.preventDefault();
    run(async()=>{
      await api('/returns','POST',{order_item_id:Number(picker.value),reason:reason.value});
      await orderDetails(id);
      $('message').textContent='Your return request was submitted.';
    });
  };
}

async function orderDetails(id) {
  clear('Order #'+id,'Orders');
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
  if(detail.payment.Status==='paid') orderInvoiceLinks(id,view);
  const allowed=new Set(detail.returnable_item_ids||[]);
  requestReturn(id,(detail.order.Items||[]).filter(item=>allowed.has(item.id)),view);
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
    if(order.can_invoice) orderInvoiceLinks(order.id,row);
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

async function notifications() {
  clear('Notifications');
  const view=el('div','');
  const data=await api('/notifications');
  if(!view.isConnected)return;
  if(!data.items.length){el('p','No notifications yet.',view);return;}
  if(data.unread) btn('Mark all as read',async()=>{
    await api('/notifications/read','POST');
    await notifications();
  },view);
  for(const notice of data.items) {
    const card=el('article','',view);
    if(!notice.read_at) card.classList.add('notification-unread');
    el('p',notice.message,card);
    el('small',new Date(notice.created_at).toLocaleString('en-IN'),card);
    if(notice.order_id) btn('View order',()=>orderDetails(notice.order_id),card);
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
$('auth').hidden=true;$('app').hidden=false;const n=$('nav');n.replaceChildren();$('app').classList.add('account-layout');n.classList.add('account-menu');n.setAttribute('aria-label',isAdmin?'Admin navigation':isExecutive?'Delivery executive navigation':'My Account navigation');if(isCustomer)for(const [label,fn] of [['My Account',profile],['Shop',catalog],['Cart',cart],['My Wishlist',wishlist],['Addresses',addresses],['Orders',orders],['Notifications',notifications],['Returns',()=>report('Returns','/returns')],['Refunds',()=>report('Refunds','/refunds')]])btn(label,fn,n);if(isAdmin){for(const [label,path] of [['Dashboard','/admin/dashboard'],['Inventory','/admin/inventory'],['Admin orders','/admin/orders'],['Payments','/admin/payments'],['Customers','/admin/customers'],['Sales','/admin/reports/sales'],['Admin returns','/admin/returns'],['Admin refunds','/admin/refunds'],['Admin reviews','/admin/reviews'],['Delivery areas','/admin/delivery-areas'],['Coupons','/admin/coupons']])btn(label,()=>label==='Dashboard'?dashboardView():label==='Inventory'?inventoryMenu():report(label,path),n);btn('Delivery executives',deliveryExecutiveAdmin,n);btn('Manage shop',adminActions,n);const a=el('a','Orders CSV',n);a.href='/api/admin/reports/orders.csv'}if(isExecutive)btn('Assigned deliveries',executiveOrders,n);btn('Change password',changePassword,n);btn('Logout',async()=>{await sessionTracker.clear();await api('/auth/logout','POST');location.replace('/login')},n);if(isAdmin)await dashboardView();else if(isExecutive)await executiveOrders();else {const view=new URLSearchParams(location.search).get("view");if(view==="orders")await orders();else if(view==="notifications")await notifications();else await profile()}}
async function executiveOrders(page=1) {
  clear('Assigned deliveries');
  const view=el('div','');
  btn('Refresh',()=>executiveOrders(page),view);
  const data=await api('/delivery-executive/orders?page='+page);
  if(!view.isConnected)return;
  if(!data.items.length)el('p','You have no assigned deliveries.',view);
  for(const order of data.items) {
    const card=el('article','',view);
    el('h3','Order #'+order.id,card);
    el('p',orderStatusLabel(order.status,'delivery'),card);
    el('p',order.delivery_address,card);
    const paid=order.payment_status==='paid';
    let paymentLabel=paid?'✓ Payment done':'Payment '+order.payment_status;
    if(order.cash_due) {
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
    if(order.status==='packed')
      action('Mark dispatched',()=>api(route+'/status','PUT',{status:'shipped'}));
    if(order.can_mark_payment)
      action('Mark payment done',()=>api(route+'/cash-payment','PUT'),'Confirm receipt of '+money(order.amount_paise)+' in cash?');
    else if(paid)
      btn('Payment done',()=>{},card).disabled=true;
    if(order.status==='shipped'&&(paid||order.amount_paise===0))
      action('Mark delivered',()=>api(route+'/status','PUT',{status:'delivered'}),'Confirm delivery of order #'+order.id+'?');
  }
  const nav=el('div','',view);
  nav.className='page-controls';
  btn('Previous',()=>executiveOrders(page-1),nav).disabled=page===1;
  el('span','Page '+page,nav);
  btn('Next',()=>executiveOrders(page+1),nav).disabled=page*10>=data.total;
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

async function reviews(id){clear('Product reviews');const d=await api('/products/'+id+'/reviews');el('h3',d.average_rating.toFixed(1)+' / 5 ('+d.total+' reviews)');for(const r of d.items)el('article',r.rating+' / 5 — '+r.comment);form([['rating','number'],['comment','text']],async v=>{await api('/products/'+id+'/review','PUT',{rating:Number(v.rating),comment:v.comment});await reviews(id)});btn('Delete my review',async()=>{await api('/products/'+id+'/review','DELETE');await reviews(id)})}
function adminActions(){clear('Manage shop');
 const staff=el('article','');
 el('h3','Create admin account',staff);
 const createAdmin=form([['name','text'],['email','email'],['password','password']],async values=>{
   await api('/admin/administrators','POST',values);
   createAdmin.reset();
   $('message').textContent='Admin account created.';
 },staff);
 Object.assign(createAdmin.elements.password,{placeholder:'Password (6–15 characters: A–Z, a–z, 0–9, @ # $ % & !)',minLength:6,maxLength:15,pattern:"[A-Za-z0-9@#$%&!]{6,15}",autocomplete:'new-password'});
 createAdmin.querySelector('button').textContent='Create admin account';
 const action=(title,fields,fn)=>{const a=el('article','');el('h3',title,a);form(fields,async v=>{await fn(v);$('message').textContent='Saved successfully'},a)};
 action('Add product image',[['id','number'],['url','url']],v=>api('/admin/products/'+v.id+'/images','POST',{url:v.url}));
 action('Remove product image',[['id','number'],['image','number']],v=>api('/admin/products/'+v.id+'/images/'+v.image,'DELETE'));
 action('Update product',[['id','number'],['name','text'],['sku','text'],['description','text'],['category_id','number'],['price_paise','number']],v=>api('/admin/products/'+v.id,'PUT',{name:v.name,sku:v.sku,description:v.description,category_id:Number(v.category_id),price_paise:Number(v.price_paise)}));
 action('Deactivate product',[['id','number']],v=>api('/admin/products/'+v.id,'DELETE'));
 action('Update category',[['id','number'],['name','text']],v=>api('/admin/categories/'+v.id,'PUT',{name:v.name}));
 action('Shipment',[['id','number'],['courier','text'],['tracking_number','text'],['expected_delivery','datetime-local']],v=>api('/admin/orders/'+v.id+'/shipment','PUT',{courier:v.courier,tracking_number:v.tracking_number,expected_delivery:new Date(v.expected_delivery).toISOString()}));
 action('Return decision',[['id','number'],['status','text'],['note','text'],['restock','text'],['reference','text']],v=>api('/admin/returns/'+v.id+'/status','PUT',{status:v.status,note:v.note,restock:v.restock==='true',reference:v.reference==='-'?'':v.reference}));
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
  if(!view.isConnected) return;
  const grid=el('div','',view);
  grid.className='grid';
  renderDashboardCards(grid,metrics);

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
    for(const row of rows) {
      const line=el('div',row.day+' — '+money(row.gross_paise),history);
      const bar=el('progress','',line);
      bar.max=max;
      bar.value=row.gross_paise;
      bar.style.display='block';
      bar.style.width='100%';
    }
  },view);
}
