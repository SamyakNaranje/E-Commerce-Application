'use strict';
(async()=>{
const $=id=>document.getElementById(id), money=n=>new Intl.NumberFormat('en-IN',{style:'currency',currency:'INR'}).format(n/100);
const grid=document.querySelector('.products'), bag=$('bag-dialog'), checkout=$('checkout'), area=$('area');
let items=[], cart=[], current, key, placed=false;
const guestKey = 'beauty-hub-guest-cart';
let guest = JSON.parse(sessionStorage.getItem(guestKey) || '[]');
let shopper;
const savedProducts = new Set();
const pendingWishlistKey = 'beauty-hub-pending-wishlist';

function updateWishlistHeart(control, id) {
  const saved = savedProducts.has(id);
  control.textContent = saved ? '♥︎' : '♡';
  control.setAttribute('aria-pressed', String(saved));
  control.title = saved ? 'Remove from wishlist' : 'Add to wishlist';
}

function wishlistHeart(product, card) {
  const control = button('', async () => {
    if (!shopper) {
      sessionStorage.setItem(pendingWishlistKey, String(product.id));
      location.assign('/login?next=wishlist');
      return;
    }
    const saved = savedProducts.has(product.id);
    control.disabled = true;
    try {
      await api('/wishlist/'+product.id, saved ? 'DELETE' : 'PUT');
      if (saved) savedProducts.delete(product.id);
      else savedProducts.add(product.id);
      for (const heart of grid.querySelectorAll('.wishlist-heart[data-product-id="'+product.id+'"]'))
        updateWishlistHeart(heart, product.id);
      $('shop-status').textContent = saved ? 'Removed from wishlist' : 'Added to wishlist';
    } finally {
      control.disabled = false;
    }
  }, card);
  control.className = 'wishlist-heart';
  control.dataset.productId = product.id;
  control.setAttribute('aria-label', 'Wishlist: '+product.name);
  updateWishlistHeart(control, product.id);
}

function saveGuest() { sessionStorage.setItem(guestKey, JSON.stringify(guest)); }
function showGuest() {
  cart = guest.map(row => ({...row, available:true, subtotal_paise:row.quantity * row.product.price_paise}));
  renderCart();
}
async function mergeGuest() {
  const existing = (await api('/cart')).items;
  while (guest.length) {
    const row = guest[0];
    const previous = existing.find(item => item.product.id === row.product.id);
    if (row.owner !== shopper.id) {
      row.owner = shopper.id;
      row.target = (previous?.quantity || 0) + row.quantity;
      saveGuest();
    }
    try {
      await api('/cart/' + row.product.id, 'PUT', {quantity:row.target});
    } catch (err) {
      throw Error(row.product.name + ': ' + err.message + '. Update the quantity in your cart.');
    }
    guest.shift();
    saveGuest();
  }
}
function node(tag,text,parent){const e=document.createElement(tag);e.textContent=text;parent.append(e);return e}
function button(text,fn,parent){const b=node('button',text,parent);b.type='button';b.className='button';b.onclick=()=>run(fn);return b}
async function api(path,method='GET',body){const r=await fetch('/api'+path,{method,credentials:'same-origin',headers:body?{'Content-Type':'application/json'}:{},body:body?JSON.stringify(body):undefined});sessionTracker.observe(r);if(r.status===401){location.assign('/login?next=checkout');throw Error('Sign in required')}if(r.status===204)return;const d=await r.json();if(!r.ok)throw Error(d.error||'Request failed');return d}
async function run(fn){try{await fn()}catch(e){$('shop-status').textContent=e.message;alert(e.message)}}
const catalogPhotoSKUs = new Set([
  'bp-blush',
  'bp-hoops',
  'bp-tote',
  'bp-serum',
  'bp-pearls',
  'bp-crossbody',
  'bp-rose-matte',
  'bp-peach-nude',
  'bp-berry-lip',
  'bp-pink-gloss',
  'bp-kajal-pencil',
  'bp-face-powder',
  'bp-rose-wash',
  'bp-aloe-wash',
  'bp-cloud-moisturizer',
  'bp-aloe-moisturizer',
  'bp-cream-moisturizer',
  'bp-sun-cream',
  'bp-rose-kit',
  'bp-saffron-kit',
  'bp-pearl-kit',
  'bp-wax-beads',
  'bp-threading-cotton',
  'bp-mask-brushes'
]);
function photo(parent,p){const e=node('div','',parent);e.className=catalogPhotoSKUs.has(p.sku) ? 'photo ' + p.sku.slice(3) : 'photo';const img=p.image;if(img){try{const u=new URL(img);if(u.protocol==='https:'||img.startsWith('data:image/jpeg;base64,')){const i=node('img','',e);i.src=u.href;i.alt=p.name;i.style.cssText='width:100%;height:100%;object-fit:cover'}}catch{}}return e}
const search=$('search'), filters=node('form','',grid.parentElement);
grid.parentElement.insertBefore(filters,grid);
filters.style.cssText='display:flex;flex-wrap:wrap;gap:12px;align-items:end;margin:0 0 18px';
for(const old of grid.parentElement.querySelectorAll('.filters,[name=category]'))old.hidden=true;
function field(title,tag){const label=node('label',title,filters);label.style.cssText='display:grid;gap:4px;flex:1 1 120px';const input=node(tag,'',label);input.style.cssText='min-height:44px;max-width:100%;border:1px solid #cdb3b6;border-radius:8px;padding:6px;background:white';return input}
function option(sel,value,title){const o=node('option',title,sel);o.value=value}
const category=field('Category','select');option(category,'','All categories');
const min=field('Min price (₹)','input'),max=field('Max price (₹)','input');
for(const i of [min,max]){i.type='number';i.min='0';i.max='10000000';i.step='0.01';i.placeholder='Any'}
const rating=field('Rating','select');option(rating,'','Any rating');for(const n of [4,3,2,1])option(rating,n,n+' stars & above');
const sort=field('Sort by','select');for(const [v,t] of [['newest','Newest'],['price_asc','Price: low to high'],['price_desc','Price: high to low'],['rating','Highest rated'],['name','Name A–Z']])option(sort,v,t);
const stock=field('In stock only','input');stock.type='checkbox';
const suggestions=node('datalist','',search.parentElement);suggestions.id='product-suggestions';search.setAttribute('list',suggestions.id);search.maxLength=200;search.autocomplete='off';
const status=node('p','',grid.parentElement);status.setAttribute('role','status');grid.parentElement.insertBefore(status,grid);
const pager=node('div','',grid.parentElement);grid.after(pager);pager.style.cssText='display:flex;gap:12px;align-items:center;margin-top:16px';
let page=1,total=0,sequence=0,timer;
const prev=button('Previous',()=>refresh(page-1),pager),next=button('Next',()=>refresh(page+1),pager);
function params(p){const q=new URLSearchParams({page:String(p),search:search.value.trim(),sort:sort.value});if(category.value)q.set('category_id',category.value);if(rating.value)q.set('min_rating',rating.value);if(stock.checked)q.set('in_stock','true');if(!filters.checkValidity())throw Error('Please enter a valid price range.');if(min.value&&max.value&&Number(min.value)>Number(max.value))throw Error('Minimum price cannot exceed maximum price.');if(min.value)q.set('min_price',String(Math.round(Number(min.value)*100)));if(max.value)q.set('max_price',String(Math.round(Number(max.value)*100)));return q}
function render(){grid.replaceChildren();for(const p of items){const a=node('article','',grid);photo(a,p);wishlistHeart(p,a);node('p',p.category?.name||'',a).className='category';node('h3',p.name,a);node('p',money(p.price_paise),a).className='price';const actions=node('div','',a);actions.className='product-actions';button('Add to cart',()=>add(p.id),actions);button('Details',()=>details(p.id),actions)}$('no-products').hidden=items.length>0;status.textContent=total+' products • Page '+page+' of '+Math.max(1,Math.ceil(total/20));prev.disabled=page<=1;next.disabled=page*20>=total}
async function refresh(p=1){const id=++sequence;try{const q=params(p);status.textContent='Searching products…';const d=await api('/products?'+q);if(id!==sequence)return;items=d.items;total=d.total;page=p;render();suggestions.replaceChildren();if(search.value.trim().length>=2){for(const name of [...new Set(items.map(x=>x.name))].slice(0,8))option(suggestions,name,name)}}catch(e){if(id===sequence){status.textContent=e.message; suggestions.replaceChildren()}}}
function schedule(){clearTimeout(timer);sequence++;suggestions.replaceChildren();timer=setTimeout(()=>refresh(1),300)}
filters.onsubmit=e=>{e.preventDefault();clearTimeout(timer);refresh(1)};
filters.onchange=schedule;
button('Reset filters',()=>{filters.reset();search.value='';clearTimeout(timer);refresh(1)},filters);
async function load(){
  const session = await fetch('/api/auth/me', {credentials:'same-origin'});
  sessionTracker.observe(session);
  if (session.ok) shopper = await session.json();
  else if (session.status !== 401) throw Error('Unable to load your account');
  if (shopper) {
    try {
      const rows = await api('/wishlist');
      for (const row of rows) savedProducts.add(row.ProductID);
      if (new URLSearchParams(location.search).get('wishlist')==='1') {
        const selected = sessionStorage.getItem(pendingWishlistKey);
        sessionStorage.removeItem(pendingWishlistKey);
        history.replaceState(null,'','/');
        if (selected && /^[1-9][0-9]*$/.test(selected)) {
          await api('/wishlist/'+selected,'PUT');
          savedProducts.add(Number(selected));
          $('shop-status').textContent='Added to wishlist';
        }
      }
    } catch (error) {
      $('shop-status').textContent=error.message;
    }
  }
  for(const cat of await api('/categories'))option(category,cat.id,cat.name);await refresh();await sync();if(new URLSearchParams(location.search).get('checkout')==='1'){history.replaceState(null,'','/');await open();if(cart.length)await startCheckout()}}
async function sync(){
  if (!shopper || guest.length) { showGuest(); return; }
  cart=(await api('/cart')).items;
  renderCart();
}
function renderCart(){const count=cart.reduce((n,x)=>n+x.quantity,0);$('bag-count').textContent=count;$('floating-cart-count').textContent=count;$('floating-cart').hidden=!count;document.body.classList.toggle('has-cart',!!count);$('empty-bag').hidden=!!count;$('bag-summary').hidden=!count;$('subtotal').textContent=money(cart.reduce((n,x)=>n+x.subtotal_paise,0));const list=$('bag-items');list.replaceChildren();for(const x of cart){const row=node('li','',list);row.className='bag-row';photo(row,x.product);node('strong',x.product.name+' — '+money(x.subtotal_paise)+(x.available?'':' (Unavailable)'),row);const q=node('div','',row);q.className='quantity';button('−',()=>change(x.product.id,x.quantity-1),q);node('span',x.quantity,q);button('+',()=>change(x.product.id,x.quantity+1),q)}}
async function change(id,q){
  if (!shopper || guest.length) {
    if(q>1000) throw Error('Maximum quantity is 1000');
    const row = guest.find(x=>x.product.id===id);
    if (!q) guest=guest.filter(x=>x.product.id!==id);
    else if(row) {row.quantity=q; delete row.owner; delete row.target;}
    else guest.push({product:items.find(p=>p.id===id),quantity:q});
    saveGuest();await sync();return;
  }
  await api('/cart/'+id,q?'PUT':'DELETE',q?{quantity:q}:undefined);await sync()}
async function add(id){await change(id,(cart.find(x=>x.product.id===id)?.quantity||0)+1);$('shop-status').textContent='Added to cart'}
async function details(id){const d=await api('/products/'+id);current=id;$('product-title').textContent=d.product.name;$('detail-description').textContent=d.product.description;$('detail-price').textContent=money(d.product.price_paise);const ph=$('detail-photo');ph.className='photo';ph.replaceChildren();photo(ph,{...d.product,image:d.images?.[0]?.URL});$('detail-add').disabled=!d.available;$('product-dialog').showModal()}
function step(id,title){$('bag-title').textContent=title;for(const k of ['bag-view','checkout','confirmation'])$(k).hidden=k!==id}
async function open(){await sync();step('bag-view','Your cart');if(!bag.open)bag.showModal()}
$('open-bag').onclick=()=>run(open);$('floating-cart').onclick=()=>run(open);$('detail-add').onclick=()=>run(async()=>{await add(current);$('product-dialog').close()});
for(const b of document.querySelectorAll('[data-close]'))b.onclick=()=>b.closest('dialog').close();
search.oninput=schedule;search.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();clearTimeout(timer);refresh(1)}};
$('start-checkout').onclick=()=>run(startCheckout);
async function startCheckout(){
  if(!shopper){location.assign('/login?next=checkout');return}
  if(guest.length){try{await mergeGuest()}finally{await sync()}}
  if(cart.some(x=>!x.available)){alert('Remove unavailable items first');return}step('checkout','Checkout');area.value='delivery';$('delivery-address').hidden=false;$('delivery-address').disabled=false;$('checkout-subtotal').textContent=$('subtotal').textContent;$('delivery-fee').textContent='Calculated at order placement';$('checkout-total').textContent='Calculated at order placement'};
$('back-to-bag').onclick=()=>step('bag-view','Your cart');$('edit-order').onclick=()=>bag.close();
const coupon=node('input','',checkout);coupon.placeholder='Coupon code (optional)';coupon.name='coupon';checkout.insertBefore(coupon,checkout.querySelector('button[type=submit]'));
checkout.onsubmit=e=>{e.preventDefault();if(placed)return;run(async()=>{const submit=checkout.querySelector('button[type=submit]');submit.disabled=true;try{const v=Object.fromEntries(new FormData(checkout));const delivery=await api('/delivery/'+encodeURIComponent(v.addressPin));if(!delivery.serviceable)throw Error('Delivery unavailable for this PIN');const a=await api('/addresses','POST',{recipient:v.customerName,phone:v.customerPhone,line:v.addressLine,city:v.addressTown,postal_code:v.addressPin});key=key||Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('');const o=await api('/checkout','POST',{address_id:a.id,coupon:v.coupon,method:v.paymentMethod==='upi'?'upi':'cod',idempotency_key:key});placed=true;key=null;step('confirmation','Order placed');$('order-message').textContent='Order #'+o.id;$('whatsapp-order').href='/account';$('whatsapp-order').removeAttribute('target');if(v.paymentMethod==='upi'){const p=await api('/orders/'+o.id+'/payment');if(p.upi_uri?.startsWith('upi://pay?')){const box=node('div','',$('confirmation'));box.id='live-payment';renderUpiPayment(box,p);const ref=node('input','',box);ref.placeholder='Transaction reference';button('Submit reference',async()=>{await api('/orders/'+o.id+'/payment/reference','POST',{reference:ref.value});box.replaceChildren();node('p','Payment awaiting verification',box)},box)}}await sync()}finally{submit.disabled=false}})};
bag.addEventListener('close',()=>{if(placed){placed=false;checkout.reset();$('live-payment')?.remove()}});
$('address-pin').addEventListener('change',()=>run(async()=>{const pin=$('address-pin').value;if(!/^[1-9][0-9]{5}$/.test(pin))return;const d=await api('/delivery/'+pin);$('delivery-fee').textContent=d.serviceable?money(d.charge_paise):'Unavailable';$('checkout-total').textContent=d.serviceable?money(cart.reduce((n,x)=>n+x.subtotal_paise,0)+d.charge_paise)+' (before coupon)':'Unavailable'}));
const account=node('a','My account',document.querySelector('nav')||document.querySelector('header'));account.href='/account';
await run(load);
})();
