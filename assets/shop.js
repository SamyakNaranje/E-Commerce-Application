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
  $('login-pane').hidden = signup;
  $('signup-pane').hidden = !signup;
  clearLoginFeedback();
  $(signup ? 'register-name' : 'login-email').focus();
}
$('show-signup').onclick = () => switchAuthForm(true);
$('show-login').onclick = () => switchAuthForm(false);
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
async function catalogSearch(search){const f=$('catalog-filters');if(!f||!f.reportValidity())return;const id=++catalogSequence;const q=new URLSearchParams({search,category_id:$('category-filter').value,page:String(catalogPage)});for(const k of ['min_rating','sort','in_stock'])if($(k).value)q.set(k,$(k).value);const min=$('min_price').value,max=$('max_price').value;if(min&&max&&Number(min)>Number(max))throw Error('Minimum price cannot exceed maximum price');for(const k of ['min_price','max_price'])if($(k).value)q.set(k,String(Math.round(Number($(k).value)*100)));const d=await api('/products?'+q);if(id!==catalogSequence||!f.isConnected)return;panel.querySelector('.grid')?.remove();$('catalog-pager')?.remove();const list=$('account-suggestions');list.replaceChildren();if(search.trim().length>=2)for(const name of [...new Set(d.items.map(p=>p.name))].slice(0,8)){const o=el('option','',list);o.value=name}const pager=el('div','');pager.id='catalog-pager';el('p',d.total+' products • Page '+catalogPage,pager);btn('Previous',()=>{catalogPage--;return catalogSearch(search)},pager).disabled=catalogPage<=1;btn('Next',()=>{catalogPage++;return catalogSearch(search)},pager).disabled=catalogPage*20>=d.total;const grid=el('div','');if(!d.items.length)el('p','No matching products. Try changing your filters.',grid);grid.className='grid';for(const p of d.items){const a=el('article','',grid);el('h3',p.name,a);el('p',p.description,a);el('p',money(p.price_paise),a);btn('Add to cart',async()=>{const c=await api('/cart');const q=c.items.find(x=>x.product.id===p.id)?.quantity||0;await api('/cart/'+p.id,'PUT',{quantity:q+1});$('message').textContent='Added to cart'},a);btn('Details',async()=>{clear(p.name);const d=await api('/products/'+p.id);el('p',d.product.description);el('p',money(d.product.price_paise));el('p',d.available?'In stock':'Out of stock');for(const x of d.images){try{const u=new URL(x.URL,location.origin);if(u.origin===location.origin||u.protocol==='https:'||x.URL.startsWith('data:image/jpeg;base64,')){const img=el('img','');img.src=u.href;img.alt=p.name;img.style.maxWidth='100%'}}catch{}}btn('Reviews',()=>reviews(p.id));btn('Back to shop',catalog)},a);btn('Reviews',()=>reviews(p.id),a);btn('Wishlist',async()=>{await api('/wishlist/'+p.id,'PUT');$('message').textContent='Saved'},a)}}
async function cart(){clear('Cart');const d=await api('/cart');for(const x of d.items){const a=el('article',x.product.name+' — '+money(x.subtotal_paise)+(x.available?'':' (Unavailable)'));btn('−',async()=>{await api('/cart/'+x.product.id,x.quantity===1?'DELETE':'PUT',x.quantity===1?undefined:{quantity:x.quantity-1});await cart()},a);el('span',' '+x.quantity+' ',a);btn('+',async()=>{await api('/cart/'+x.product.id,'PUT',{quantity:x.quantity+1});await cart()},a);btn('Remove',async()=>{await api('/cart/'+x.product.id,'DELETE');await cart()},a)}el('h3','Available total: '+money(d.available_total_paise));btn('Checkout',checkout)}
function checkout(){location.assign('/?checkout=1')}
async function payment(id){clear('Payment');const p=await api('/orders/'+id+'/payment');show(p.payment);if(p.upi_uri&&p.upi_uri.startsWith('upi://pay?')){renderUpiPayment(el('div',''),p);form([['reference','text']],async v=>{await api('/orders/'+id+'/payment/reference','POST',v);await orders()})}}
async function orders(page=1){clear('Purchase history');const view=el('div','');const d=await api('/orders?page='+page);if(!view.isConnected)return;if(!d.items.length)el('p','No orders yet.',view);for(const o of d.items){const a=orderSummary(o,view);btn('Details',async()=>{clear('Order #'+o.id);const detail=await api('/orders/'+o.id);show(detail);if(o.Status==='delivered')form([['order_item_id','number'],['reason','text']],async v=>{await api('/returns','POST',{order_item_id:Number(v.order_item_id),reason:v.reason});await orders()});show(await api('/orders/'+o.id+'/shipment'))},a);btn('Payment',()=>payment(o.id),a);btn('Cancel',async()=>{if(confirm('Cancel order?')){await api('/orders/'+o.id+'/cancel','POST');await orders()}},a)}const nav=el('div','',view);nav.className='page-controls';btn('Previous',()=>orders(page-1),nav).disabled=page<=1;el('span','Page '+page,nav);btn('Next',()=>orders(page+1),nav).disabled=page*20>=d.total;}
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
  const home = isAdmin ? '/admin' : '/account';
  if (!isAdmin && resumeCheckout) {
    location.replace('/?checkout=1');
    return;
  }
  if (!isAdmin && resumeWishlist) {
    location.replace('/?wishlist=1');
    return;
  }
  if (!isAdmin && location.pathname === '/login') {
    location.replace('/');
    return;
  }
  if (location.pathname !== home) {
    location.replace(home);
    return;
  }
$('auth').hidden=true;$('app').hidden=false;const n=$('nav');n.replaceChildren();$('app').classList.add('account-layout');n.classList.add('account-menu');n.setAttribute('aria-label',isAdmin?'Admin navigation':'My Account navigation');if(!isAdmin)for(const [label,fn] of [['My Account',profile],['Shop',catalog],['Cart',cart],['My Wishlist',wishlist],['Addresses',addresses],['Orders',orders],['Returns',()=>report('Returns','/returns')],['Refunds',()=>report('Refunds','/refunds')]])btn(label,fn,n);if(isAdmin){for(const [label,path] of [['Dashboard','/admin/dashboard'],['Inventory','/admin/inventory'],['Admin orders','/admin/orders'],['Payments','/admin/payments'],['Customers','/admin/customers'],['Sales','/admin/reports/sales'],['Admin returns','/admin/returns'],['Admin refunds','/admin/refunds'],['Admin reviews','/admin/reviews'],['Delivery areas','/admin/delivery-areas'],['Coupons','/admin/coupons']])btn(label,()=>label==='Dashboard'?dashboardView():label==='Inventory'?inventoryMenu():report(label,path),n);btn('Manage shop',adminActions,n);const a=el('a','CSV report',n);a.href='/api/admin/reports/sales.csv'}btn('Change password',changePassword,n);btn('Logout',async()=>{await sessionTracker.clear();await api('/auth/logout','POST');location.replace('/login')},n);if(isAdmin)await dashboardView();else if(new URLSearchParams(location.search).get("view")==="orders")await orders();else await profile()}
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
init().catch(e=>{$('message').textContent=e.message});

async function reviews(id){clear('Product reviews');const d=await api('/products/'+id+'/reviews');el('h3',d.average_rating.toFixed(1)+' / 5 ('+d.total+' reviews)');for(const r of d.items)el('article',r.rating+' / 5 — '+r.comment);form([['rating','number'],['comment','text']],async v=>{await api('/products/'+id+'/review','PUT',{rating:Number(v.rating),comment:v.comment});await reviews(id)});btn('Delete my review',async()=>{await api('/products/'+id+'/review','DELETE');await reviews(id)})}
function adminActions(){clear('Manage shop');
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
