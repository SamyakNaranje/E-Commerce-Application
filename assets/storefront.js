'use strict';
(async()=>{
const $=id=>document.getElementById(id), money=n=>new Intl.NumberFormat('en-IN',{style:'currency',currency:'INR'}).format(n/100);
const grid=document.querySelector('.products'), bag=$('bag-dialog'), checkout=$('checkout');
let items=[], cart=[], current, key, savedCheckoutAddress, placed=false;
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
function photo(parent,p){const e=node('div','',parent);e.className=catalogPhotoSKUs.has(p.sku) ? 'photo ' + p.sku.slice(3) : 'photo';const img=p.image;if(img){try{const u=new URL(img);if(u.protocol==='https:'||img.startsWith('data:image/jpeg;base64,')){const i=node('img','',e);i.src=u.href;i.alt=p.name;i.style.cssText='width:100%;height:100%;object-fit:contain'}}catch{}}return e}
const search=$('search'), filters=node('form','',grid.parentElement);
grid.parentElement.insertBefore(filters,grid);
filters.className='catalog-filters';
for(const old of grid.parentElement.querySelectorAll('.filters,[name=category]'))old.hidden=true;
function field(title,tag){const label=node('label',title,filters);return node(tag,'',label)}
function option(sel,value,title){const o=node('option',title,sel);o.value=value}
const category=field('Category','select');option(category,'','All categories');
const brand=field('Brand','select');option(brand,'','All brands');
const min=field('Min price (₹)','input'),max=field('Max price (₹)','input');
for(const i of [min,max]){i.type='number';i.min='0';i.max='10000000';i.step='0.01';i.placeholder='Any'}
const rating=field('Rating','select');option(rating,'','Any rating');for(const n of [4,3,2,1])option(rating,n,n+' stars & above');
const sort=field('Sort by','select');for(const [v,t] of [['newest','Newest'],['price_asc','Price: low to high'],['price_desc','Price: high to low'],['popularity','Popularity'],['rating','Highest rated'],['name','Name A–Z']])option(sort,v,t);
const stock=field('In stock only','input');stock.type='checkbox';
const suggestions=node('datalist','',search.parentElement);suggestions.id='product-suggestions';search.setAttribute('list',suggestions.id);search.maxLength=200;search.autocomplete='off';
const status=node('p','',grid.parentElement);status.setAttribute('role','status');grid.parentElement.insertBefore(status,grid);
const pager=node('div','',grid.parentElement);grid.after(pager);pager.className='product-pagination';
const mobileProductGrid = window.matchMedia('(max-width: 48rem)');
const mobilePageSize = 6;
mobileProductGrid.addEventListener('change', () => refresh(1));
let page=1,total=0,sequence=0,timer;
const prev=button('Previous',()=>refresh(page-1),pager),next=button('Next',()=>refresh(page+1),pager);
function params(p,pageSize){const q=new URLSearchParams({page:String(p),page_size:String(pageSize),search:search.value.trim(),sort:sort.value});if(category.value)q.set('category_id',category.value);if(brand.value)q.set('brand',brand.value);if(rating.value)q.set('min_rating',rating.value);if(stock.checked)q.set('in_stock','true');if(!filters.checkValidity())throw Error('Please enter a valid price range.');if(min.value&&max.value&&Number(min.value)>Number(max.value))throw Error('Minimum price cannot exceed maximum price.');if(min.value)q.set('min_price',String(Math.round(Number(min.value)*100)));if(max.value)q.set('max_price',String(Math.round(Number(max.value)*100)));return q}
function shareProduct(product) {
  const url = new URL('/',location.origin);
  url.searchParams.set('product',product.id);
  const link = url.href;
  const shareLink=$('share-link');
  const shareStatus=$('share-status');
  shareLink.value=link;
  shareStatus.textContent='';
  $('share-product-title').textContent='Share '+product.name;
  $('share-sms').href='sms:?body='+encodeURIComponent(product.name+' — '+link);
  const nativeShare=$('share-apps');
  const data={title:product.name,url:link};
  nativeShare.hidden=typeof navigator.share!=='function' || (navigator.canShare && !navigator.canShare(data));
  nativeShare.onclick=async()=>{
    try { await navigator.share(data); }
    catch (error) {
      if (error.name!=='AbortError') shareStatus.textContent='Choose SMS or copy the link to share it.';
    }
  };
  $('share-copy').onclick=async()=>{
    try {
      await navigator.clipboard.writeText(link);
      shareStatus.textContent='Link copied.';
    } catch {
      shareLink.focus();
      shareLink.select();
      shareStatus.textContent='Copy the selected link.';
    }
  };
  $('share-dialog').showModal();
}

function productPrice(parent,p) {
  node('strong',money(p.price_paise),parent);
  if(p.mrp_paise>p.price_paise){
    node('del',money(p.mrp_paise),parent);
    node('small','Save '+money(p.mrp_paise-p.price_paise),parent);
  }
}

function render(){grid.replaceChildren();for(const p of items){const a=node('article','',grid);const media=node('div','',a);media.className='card-media';photo(media,p);wishlistHeart(p,a);node('p',p.category?.name||'',a).className='category';node('h3',p.name,a);const price=node('p','',a);price.className='price product-price';productPrice(price,p);const actions=node('div','',a);actions.className='product-actions';button(p.available?'Add to cart':'Out of stock',()=>add(p.id),actions).disabled=!p.available;button('Details',()=>details(p.id),actions);const share=button('',()=>shareProduct(p),actions);share.className='product-share';share.setAttribute('aria-label','Share '+p.name);share.title='Share product';const glyph=node('span','↑',share);glyph.className='share-glyph';glyph.setAttribute('aria-hidden','true')}$('no-products').hidden=items.length>0;pager.hidden=!mobileProductGrid.matches;
status.textContent=total+' products'+(mobileProductGrid.matches?' • Page '+page+' of '+Math.max(1,Math.ceil(total/mobilePageSize)):'');
prev.disabled=page<=1;
next.disabled=page*mobilePageSize>=total}
async function refresh(p=1) {
  const id=++sequence;
  const mobile=mobileProductGrid.matches;
  try {
    const q=params(mobile ? p : 1,mobile ? mobilePageSize : 20);
    status.textContent='Searching products…';
    const first=await api('/products?'+q);
    if(id!==sequence) return;
    const products=[...first.items];
    if(!mobile) {
      for(let number=2;number<=Math.ceil(first.total/first.page_size);number++) {
        q.set('page',number);
        const batch=await api('/products?'+q);
        if(id!==sequence) return;
        products.push(...batch.items);
      }
    }
    items=products;
    total=first.total;
    page=mobile ? p : 1;
    render();
    suggestions.replaceChildren();
    if(search.value.trim().length>=2) {
      for(const name of [...new Set(items.map(product=>product.name))].slice(0,8))
        option(suggestions,name,name);
    }
  } catch(error) {
    if(id===sequence) { status.textContent=error.message; suggestions.replaceChildren(); }
  }
}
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
  const [categories,brands]=await Promise.all([api('/categories'),api('/brands')]);
  for(const cat of categories)option(category,cat.id,cat.name);
  for(const name of brands)option(brand,name,name);await refresh();
  const query = new URLSearchParams(location.search);
  const sharedProduct = query.get('product');
  if (/^[1-9][0-9]{0,18}$/.test(sharedProduct || '')) {
    try { await details(sharedProduct); }
    catch { $('shop-status').textContent='This shared product is unavailable.'; }
  }
  await sync();
  if(query.get('checkout')==='1'){history.replaceState(null,'','/');await open();if(cart.length)await startCheckout()}
}
async function sync(){
  if (!shopper || guest.length) { showGuest(); return; }
  cart=(await api('/cart')).items;
  renderCart();
}
function renderCart(){const count=cart.reduce((n,x)=>n+x.quantity,0);$('bag-count').textContent=count;$('floating-cart-count').textContent=count;$('floating-cart').hidden=!count;document.body.classList.toggle('has-cart',!!count);$('empty-bag').hidden=!!count;$('bag-summary').hidden=!count;$('subtotal').textContent=money(cart.reduce((n,x)=>n+x.subtotal_paise,0));const list=$('bag-items');list.replaceChildren();for(const x of cart){const row=node('li','',list);row.className='bag-row';photo(row,x.product);node('strong',x.product.name+' — '+money(x.subtotal_paise)+(x.available?'':' (Unavailable)'),row);const q=node('div','',row);q.className='quantity';button('−',()=>change(x.product.id,x.quantity-1),q);node('span',x.quantity,q);button('+',()=>change(x.product.id,x.quantity+1),q)}}
async function change(id,q,product){
  if (!shopper || guest.length) {
    if(q>1000) throw Error('Maximum quantity is 1000');
    const row = guest.find(x=>x.product.id===id);
    if (!q) guest=guest.filter(x=>x.product.id!==id);
    else if(row) {row.quantity=q; delete row.owner; delete row.target;}
    else guest.push({product:product||items.find(p=>p.id===id),quantity:q});
    saveGuest();await sync();return;
  }
  await api('/cart/'+id,q?'PUT':'DELETE',q?{quantity:q}:undefined);await sync()}
async function add(id,product){await change(id,(cart.find(x=>x.product.id===id)?.quantity||0)+1,product);$('shop-status').textContent='Added to cart'}
async function details(id) {
  const response=await api('/products/'+id);
  const {product,images,available,quantity}=response;
  current={...product,image:images[0]?.URL};
  $('product-title').textContent=product.name;
  $('detail-description').textContent=product.description;
  const price=$('detail-price');
  price.replaceChildren();
  productPrice(price,product);
  const metadata=$('detail-stock');
  metadata.textContent=[product.brand,available?'In stock · '+quantity+' available':'Out of stock',product.expiry_date?'Expiry '+product.expiry_date:''].filter(Boolean).join(' · ');
  $('detail-wholesale').textContent='';
  const preview=$('detail-photo');
  const renderImage=image=>{preview.replaceChildren();photo(preview,{...product,image})};
  renderImage(current.image);
  const gallery=$('detail-gallery');
  gallery.replaceChildren();
  if(images.length>1)images.forEach((image,index)=>button('Photo '+(index+1),()=>renderImage(image.URL),gallery));
  $('detail-add').disabled=!available;
  $('product-dialog').showModal();
  if(shopper?.wholesale_approved && shopper.customer_type==='wholesale'){
    try {
      const offer=await api('/products/'+id+'/wholesale');
      if(current.id===product.id && offer.eligible)$('detail-wholesale').textContent='Wholesale: '+money(offer.price_paise)+' each for '+offer.min_quantity+' or more.';
    } catch(error){$('shop-status').textContent=error.message;}
  }
}
function step(id,title){$('bag-title').textContent=title;for(const k of ['bag-view','checkout','confirmation'])$(k).hidden=k!==id}
async function open(){await sync();step('bag-view','Your cart');if(!bag.open)bag.showModal()}
$('open-bag').onclick=()=>run(open);$('floating-cart').onclick=()=>run(open);$('detail-add').onclick=()=>run(async()=>{await add(current.id,current);$('product-dialog').close()});
for(const b of document.querySelectorAll('[data-close]'))b.onclick=()=>b.closest('dialog').close();
search.oninput=schedule;search.onkeydown=e=>{if(e.key==='Enter'){e.preventDefault();clearTimeout(timer);refresh(1)}};
const savedAddressSelect=$('checkout-saved-address');
let accountAddresses=[];
async function loadCheckoutAddresses() {
  const current=savedAddressSelect.value;
  accountAddresses=await api('/addresses');
  savedAddressSelect.replaceChildren();
  option(savedAddressSelect,'','Enter a new address');
  for(const addr of accountAddresses)
    option(savedAddressSelect,String(addr.id),addr.Line+' · '+addr.City+' '+addr.PostalCode);
  if(accountAddresses.some(addr=>String(addr.id)===current))savedAddressSelect.value=current;
  $('checkout-saved-address-label').hidden=!accountAddresses.length;
}

savedAddressSelect.addEventListener('change',()=>{
  const address=accountAddresses.find(row=>String(row.id)===savedAddressSelect.value);
  if(!address)return;
  $('customer-name').value=address.Recipient;
  $('customer-phone').value=address.Phone;
  $('customer-phone').setCustomValidity('');
  $('address-line').value=address.Line;
  $('address-town').value=address.City;
  $('address-pin').value=address.PostalCode;
  checkout.elements.latitude.value='';
  checkout.elements.longitude.value='';
  updateFulfillment();
});

$('start-checkout').onclick=()=>run(startCheckout);
async function startCheckout() {
  if (!shopper) { location.assign('/login?next=checkout'); return; }
  if (guest.length) { try { await mergeGuest(); } finally { await sync(); } }
  if (!cart.length) return;
  if (cart.some(row=>!row.available)) throw Error('Remove unavailable items before checking out.');
  step('checkout','Checkout');
  const name=$('customer-name');
  if(!name.value.trim())name.value=shopper.name||'';
  const phone=$('customer-phone');
  if(!phone.value.trim())phone.value=shopper.phone||'';
  $('checkout-error').textContent='';
  $('checkout-subtotal').textContent=$('subtotal').textContent;
  try {await loadCheckoutAddresses();} catch(error){$('checkout-error').textContent=error.message;}
  await updateFulfillment();
}
$('back-to-bag').onclick=()=>step('bag-view','Your cart');
$('edit-order').onclick=()=>bag.close();

function selectedFulfillment() {
  return checkout.elements.fulfillment.value;
}

let quoteSequence=0;
const addressFields=$('delivery-address');
const subtotalPaise=()=>cart.reduce((total,row)=>total+row.subtotal_paise,0);

function quotePath(address, coordinates) {
  const query=new URLSearchParams({city:address.city});
  if (coordinates.latitude!==undefined) query.set('latitude',coordinates.latitude);
  if (coordinates.longitude!==undefined) query.set('longitude',coordinates.longitude);
  return '/delivery/'+encodeURIComponent(address.postal_code)+'?'+query;
}

function deliveryCoordinates() {
  const {latitude,longitude}=checkout.elements;
  return latitude.value!=='' && longitude.value!==''
    ? {latitude:Number(latitude.value),longitude:Number(longitude.value)}
    : {};
}

async function updateFulfillment() {
  const sequence=++quoteSequence;
  const pickup=selectedFulfillment()==='pickup';
  addressFields.hidden=pickup;
  addressFields.disabled=pickup;
  $('pickup-note').hidden=!pickup;
  $('delivery-availability').hidden=pickup;
  $('checkout-error').textContent='';
  $('delivery-fee').textContent=pickup?'Free pickup':'Enter your city and PIN';
  $('checkout-total').textContent=pickup?money(subtotalPaise()):'Calculated at order placement';
  if(pickup) {
    try {
      const pickupInfo=await api('/pickup');
      if(sequence!==quoteSequence) return;
      $('pickup-address').textContent=pickupInfo.address;
      const link=$('pickup-map');
      link.hidden=!pickupInfo.maps_url;
      if(pickupInfo.maps_url) link.href=pickupInfo.maps_url;
    } catch {
      $('pickup-map').hidden=true;
    }
    return;
  }
  const address={city:$('address-town').value.trim(),postal_code:$('address-pin').value.trim()};
  if(!address.city || !/^[1-9][0-9]{5}$/.test(address.postal_code)) return;
  try {
    const quote=await api(quotePath(address,deliveryCoordinates()));
    if(sequence!==quoteSequence) return;
    if(!quote.serviceable) {
      $('delivery-fee').textContent='Unavailable';
      $('checkout-error').textContent=quote.message || 'Delivery is unavailable for this address.';
      return;
    }
    const subtotal=subtotalPaise();
    const charge=quote.free_delivery_above_paise>0 && subtotal>=quote.free_delivery_above_paise ? 0 : quote.charge_paise;
    $('delivery-fee').textContent=(charge===0?'Free delivery':money(charge))+(quote.distance_meters?' · '+(quote.distance_meters/1000).toFixed(1)+' km':'');
    $('checkout-total').textContent=money(subtotal+charge);
    if(quote.minimum_order_paise>subtotal)$('checkout-error').textContent='Home delivery requires an order of at least '+money(quote.minimum_order_paise)+'. Shop pickup is available.';
  } catch(error) {
    if(sequence===quoteSequence)$('checkout-error').textContent=error.message;
  }
}

checkout.addEventListener('input',event=>{
  if(['addressPin','addressTown','addressLine','customerName','customerPhone'].includes(event.target.name)) savedAddressSelect.value='';
});
checkout.addEventListener('change',event=>{
  if(['addressPin','addressTown','addressLine'].includes(event.target.name)) {
    checkout.elements.latitude.value='';
    checkout.elements.longitude.value='';
  }
  if(['fulfillment','addressPin','addressTown','addressLine','latitude','longitude'].includes(event.target.name)) updateFulfillment();
});
$('locate-delivery').onclick=()=>{
  if(!navigator.geolocation || !window.isSecureContext) {
    $('checkout-error').textContent='Current location needs HTTPS. Enter the delivery address coordinates instead.';
    return;
  }
  navigator.geolocation.getCurrentPosition(({coords})=>{
    checkout.elements.latitude.value=coords.latitude;
    checkout.elements.longitude.value=coords.longitude;
    updateFulfillment();
  },()=>{$('checkout-error').textContent='Location unavailable. Enter the delivery address coordinates instead.';},{timeout:10000});
};

const checkoutPhone=$('customer-phone');
checkoutPhone.addEventListener('input',()=>checkoutPhone.setCustomValidity(''));

async function showOrderPayment(order) {
  const box=node('div','',$('confirmation'));
  box.id='live-payment';
  try {
    const payment=await api('/orders/'+order.id+'/payment');
    if(!payment.upi_uri) return;
    renderUpiPayment(box,payment);
    const reference=node('input','',box);
    reference.placeholder='Transaction reference';
    reference.setAttribute('aria-label','UPI transaction reference');
    button('Submit reference',async()=>{
      await api('/orders/'+order.id+'/payment/reference','POST',{reference:reference.value});
      box.replaceChildren();
      node('p','Payment awaiting verification',box);
    },box);
  } catch {
    box.textContent='Your order is saved. Open My Orders to load your payment QR again.';
  }
}

checkout.onsubmit=async event=>{
  event.preventDefault();
  const submit=checkout.querySelector('button[type=submit]');
  if(placed || submit.disabled) return;
  submit.disabled=true;
  const error=$('checkout-error');
  error.textContent='';
  try {
    const values=Object.fromEntries(new FormData(checkout));
    const address={recipient:values.customerName.trim(),phone:values.customerPhone.replace(/[\s()-]/g,'').replace(/^\+91/,''),
      line:values.addressLine?.trim(),city:values.addressTown?.trim(),postal_code:values.addressPin?.trim()};
    if(!address.recipient) throw Error('Enter your name.');
    if(!/^[6-9][0-9]{9}$/.test(address.phone)) {
      checkoutPhone.setCustomValidity('Enter a valid 10-digit Indian mobile number.');
      checkoutPhone.reportValidity();
      return;
    }
    const fulfillment=selectedFulfillment();
    const payload={fulfillment,recipient:address.recipient,phone:address.phone};
    if(fulfillment==='delivery') {
      if(!address.line || !address.city || !address.postal_code) throw Error('Enter your street address, city and PIN.');
      const coordinates=deliveryCoordinates();
      const quote=await api(quotePath(address,coordinates));
      if(!quote.serviceable) throw Error(quote.message || 'Delivery is unavailable for this address.');
      const fingerprint=JSON.stringify(address);
      if(savedCheckoutAddress?.fingerprint!==fingerprint) {
        const saved=await api('/addresses','POST',address);
        savedCheckoutAddress={fingerprint,id:saved.id};
      }
      Object.assign(payload,coordinates,{address_id:savedCheckoutAddress.id});
    }
    key=key||Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('');
    const method=values.paymentMethod==='upi'?'upi':'cod';
    const order=await api('/checkout','POST',{...payload,method,idempotency_key:key});
    placed=true;
    key=null;
    step('confirmation','Order placed');
    $('order-message').textContent='Order #'+order.id+' · '+money(order.TotalPaise)+(order.Fulfillment==='pickup'?' · Shop pickup':' · Home delivery');
    $('whatsapp-order').href='/account';
    $('whatsapp-order').removeAttribute('target');
    if(method==='upi')await showOrderPayment(order);
    await sync();
  } catch (failure) {
    if (!placed) error.textContent=failure.message;
  } finally { submit.disabled=false; }
};
bag.addEventListener('close',()=>{if(placed){placed=false;checkout.reset();checkoutPhone.setCustomValidity('');$('live-payment')?.remove()}});
const account=node('a','My account',document.querySelector('nav')||document.querySelector('header'));account.href='/account';
await run(load);
})();
