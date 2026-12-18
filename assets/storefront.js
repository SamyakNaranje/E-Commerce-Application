'use strict';
(async()=>{
const $=id=>document.getElementById(id), currency=new Intl.NumberFormat('en-IN',{style:'currency',currency:'INR'}), money=n=>currency.format(n/100);
const grid=document.querySelector('.products'), bag=$('bag-dialog'), checkout=$('checkout');
let items=[], cart=[], current, key, deliverySelection, placed=false;
let detailRequest=0, checkoutStage='delivery', checkoutDeliveryCharge=null, appliedCoupon=null, upiAvailable=false, razorpayAvailable=false;
let guestCheckout=false, guestLocationOnly=false, locationRequest=0;
let guestDeliveryMethod='address', guestDeliveryArea={};
let guestVerification=null, guestOTPTimer;
const guestKey = 'beauty-hub-guest-cart';
let guest = JSON.parse(sessionStorage.getItem(guestKey) || '[]');
let shopper;
const savedProducts = new Set();

function updateWishlistHeart(control, id) {
  const saved = savedProducts.has(id);
  control.textContent = saved ? '♥︎' : '♡';
  control.setAttribute('aria-pressed', String(saved));
  control.title = saved ? 'Remove from wishlist' : 'Add to wishlist';
}

function wishlistHeart(product, card) {
  if (shopper?.role !== 'customer') return;
  const control = button('', async () => {
    const saved = savedProducts.has(product.id);
    control.disabled = true;
    try {
      await api('/wishlist/'+product.id, saved ? 'DELETE' : 'PUT');
      if (saved) savedProducts.delete(product.id);
      else savedProducts.add(product.id);
      for (const heart of document.querySelectorAll('.wishlist-heart[data-product-id="'+product.id+'"]'))
        updateWishlistHeart(heart, product.id);
      showToast(saved ? 'Removed from wishlist' : 'Added to wishlist');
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
async function api(path,method='GET',body,signal){
  const otpRequest=path.startsWith('/guest/checkout/otp/');
  const otpUnavailable='Order verification is temporarily unavailable. Please try again or contact Beauty Hub.';
  let r;
  try {r=await fetch('/api'+path,{method,credentials:'same-origin',headers:body?{'Content-Type':'application/json'}:{},body:body?JSON.stringify(body):undefined,signal});}
  catch(error){if(otpRequest)throw Error(otpUnavailable);throw error;}
  if(!path.startsWith('/guest/')){
    sessionTracker.observe(r);
    if(r.status===401){location.assign('/login?next=checkout');throw Error('Sign in required');}
  }
  if(r.status===204)return;
  let d;
  try {d=await r.json();}
  catch {
    const message=otpRequest
      ? otpUnavailable
      : 'The service returned an unexpected response. Please try again.';
    throw Error(message);
  }
  if(!r.ok){const error=new Error(d?.error||'Request failed');error.code=d?.code;throw error;}
  return d;
}
const toast=$('shop-status');
const reduceMotion=window.matchMedia('(prefers-reduced-motion: reduce)');
let toastTimeout, toastCleanup;

function showToast(message, duration=2600) {
  clearTimeout(toastTimeout);
  clearTimeout(toastCleanup);
  const host=document.activeElement?.closest('dialog[open]') || document.body;
  if(toast.parentElement!==host) host.append(toast);
  toast.textContent=message;
  toast.classList.add('is-visible');
  toastTimeout=setTimeout(()=>{
    toast.classList.remove('is-visible');
    toastCleanup=setTimeout(()=>{
      toast.textContent='';
      if(toast.parentElement!==document.body) document.body.append(toast);
    },reduceMotion.matches?0:250);
  },duration);
}

async function run(fn) {
  try { await fn(); }
  catch(error) { showToast(error.message,4500); }
}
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
function photo(parent,p){
  const e=node('div','',parent);
  e.className=catalogPhotoSKUs.has(p.sku) ? 'photo ' + p.sku.slice(3) : 'photo';
  if(p.image){
    try{
      const url=new URL(p.image,location.origin);
      const local=url.origin===location.origin && url.pathname.startsWith('/media/products/');
      if(local || url.protocol==='https:' || p.image.startsWith('data:image/jpeg;base64,')){
        const image=node('img','',e);
        image.loading='lazy';
        image.decoding='async';
        image.alt=p.name||'';
        image.style.cssText='width:100%;height:100%;object-fit:contain';
        e.style.backgroundImage='none';
        image.onerror=()=>{image.remove();e.style.removeProperty('background-image');};
        image.src=url.href;
      }
    }catch{}
  }
  return e;
}
const search=$('search'), filters=node('form','',grid.parentElement);
grid.parentElement.insertBefore(filters,grid);
filters.className='catalog-filters';
for(const old of grid.parentElement.querySelectorAll('.filters,[name=category]'))old.hidden=true;
function field(title,tag){const label=node('label',title,filters);return node(tag,'',label)}
function option(sel,value,title){const o=node('option',title,sel);o.value=value}
const category=field('Category','select');option(category,'','All categories');
const brand=field('Brand','select');option(brand,'','All brands');
$('browse-brands').addEventListener('click',()=>requestAnimationFrame(()=>brand.focus({preventScroll:true})));
const min=field('Min price (₹)','input'),max=field('Max price (₹)','input');
for(const i of [min,max]){i.type='number';i.min='0';i.max='10000000';i.step='0.01';i.placeholder='Any'}
const rating=field('Rating','select');option(rating,'','Any rating');for(const n of [4,3,2,1])option(rating,n,n+' stars & above');
const sort=field('Sort by','select');for(const [v,t] of [['newest','Newest'],['price_asc','Price: low to high'],['price_desc','Price: high to low'],['popularity','Popularity'],['rating','Highest rated'],['name','Name A–Z']])option(sort,v,t);
const stock=field('In stock only','input');stock.type='checkbox';
const suggestions=$('product-suggestions');
const searchArea=search.closest('.header-search');
search.maxLength=200;
search.autocomplete='off';

function showSearchResults(products) {
  suggestions.replaceChildren();
  if(!search.value.trim() || !searchArea.contains(document.activeElement)){
    suggestions.hidden=true;
    return;
  }
  if(!products.length)node('p','No matching products.',suggestions).setAttribute('role','status');
  for(const product of products.slice(0,6)){
    const row=button('',()=>{
      suggestions.hidden=true;
      return details(product.id);
    },suggestions);
    row.className='search-result';
    const thumb=photo(row,product);
    thumb.setAttribute('aria-hidden','true');
    const copy=node('span','',row);
    copy.className='search-result-copy';
    node('strong',product.name,copy);
    productPrice(node('small','',copy),product);
  }
  suggestions.hidden=false;
}
searchArea.addEventListener('focusout',event=>{
  if(!searchArea.contains(event.relatedTarget))suggestions.hidden=true;
});
searchArea.addEventListener('keydown',event=>{
  if(suggestions.hidden)return;
  if(event.key==='Escape'){
    event.preventDefault();
    search.focus();
    suggestions.hidden=true;
  }
  if(event.key==='ArrowDown'||event.key==='ArrowUp'){
    const rows=[...suggestions.querySelectorAll('button')];
    if(!rows.length)return;
    event.preventDefault();
    const index=rows.indexOf(document.activeElement);
    const next=event.key==='ArrowDown'?Math.min(index+1,rows.length-1):index-1;
    (rows[next]||search).focus();
  }
});
const status=node('p','',grid.parentElement);status.setAttribute('role','status');grid.parentElement.insertBefore(status,grid);
const pager=node('div','',grid.parentElement);grid.after(pager);pager.className='product-pagination';
const mobileProductGrid = window.matchMedia('(max-width: 48rem)');
const mobilePageSize = 6;
const desktopPageSize = 20;
const currentPageSize=()=>mobileProductGrid.matches?mobilePageSize:desktopPageSize;
mobileProductGrid.addEventListener('change', () => refresh(1));
let page=1,total=0,sequence=0,timer,catalogRequest;
async function changeProductPage(target) {
  await refresh(target);
  if(page!==target) return;
  $('shop-heading').focus({preventScroll:true});
  $('shop').scrollIntoView();
}
const prev=button('Previous',()=>changeProductPage(page-1),pager);
const next=button('Next',()=>changeProductPage(page+1),pager);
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

function render() {
  grid.replaceChildren();
  for(const product of items) {
    const card=node('article','',grid);
    const media=node('div','',card);
    media.className='card-media';
    const image=button('',()=>details(product.id),media);
    image.className='card-image-link';
    image.setAttribute('aria-label','View '+product.name);
    photo(image,product);
    wishlistHeart(product,card);
    node('p',product.category?.name||'',card).className='category';
    node('h3',product.name,card);
    const price=node('p','',card);
    price.className='price product-price';
    productPrice(price,product);
    const actions=node('div','',card);
    actions.className='product-actions';
    const addButton=button(product.available?'Add to cart':'Out of stock',async()=>{
      addButton.disabled=true;
      try {
        await add(product.id,product);
        showToast('Added to cart');
      } finally { addButton.disabled=false; }
    },actions);
    addButton.disabled=!product.available;
    button('Details',()=>details(product.id),actions);
    const share=button('',()=>shareProduct(product),actions);
    share.className='product-share';
    share.setAttribute('aria-label','Share '+product.name);
    share.title='Share product';
    const glyph=node('span','↑',share);
    glyph.className='share-glyph';
    glyph.setAttribute('aria-hidden','true');
  }
  for(const tile of $('category-cards').children) tile.setAttribute('aria-pressed',String(tile.dataset.category===category.value));
  $('no-products').hidden=items.length>0;
  const size=currentPageSize();
  pager.hidden=total<=size;
  status.textContent=total+' products'+(total>size?' • Page '+page+' of '+Math.ceil(total/size):'');
  prev.disabled=page<=1;
  next.disabled=page*size>=total;
}
async function refresh(p=1,prefetched) {
  const id=++sequence;
  catalogRequest?.abort();
  const request=new AbortController();
  catalogRequest=request;
  try {
    const q=params(p,currentPageSize()).toString();
    status.textContent='Searching products…';
    const first= prefetched?.query===q ? prefetched.data : await api('/products?'+q,'GET',undefined,request.signal);
    if(id!==sequence) return;
    if(p===1)showSearchResults(first.items);
    items=first.items;
    total=first.total;
    page=p;
    render();
  } catch(error) {
    if(id===sequence && error.name!=='AbortError') { status.textContent=error.message; suggestions.hidden=true; }
  } finally {
    if(catalogRequest===request)catalogRequest=undefined;
  }
}
function schedule(){clearTimeout(timer);sequence++;catalogRequest?.abort();suggestions.hidden=true;timer=setTimeout(()=>refresh(1),300)}
filters.onsubmit=e=>{e.preventDefault();clearTimeout(timer);refresh(1)};
filters.onchange=schedule;
button('Reset filters',()=>{filters.reset();search.value='';clearTimeout(timer);refresh(1)},filters);
function startCategoryMotion(rail) {
  const motion=$('category-motion');
  if(!motion)return;
  const reducedMotion=matchMedia('(prefers-reduced-motion: reduce)');
  const originals=[...rail.children];
  const repeats=[];
  function appendRepeat() {
    originals.forEach(card=>{
      const repeat=card.cloneNode(true);
      repeat.tabIndex=-1;
      repeat.setAttribute('aria-hidden','true');
      repeat.addEventListener('click',()=>card.click());
      rail.append(repeat);
      repeats.push(repeat);
    });
  }
  let paused=false;
  let pointerActive=false;
  let visible=false;
  let period=0;
  let position=0;
  let lastFrame=0;
  let lastScroll=0;

  rail.addEventListener('pointerdown',()=>{pointerActive=true});
  for(const event of ['pointerup','pointercancel'])window.addEventListener(event,()=>{pointerActive=false});
  motion.onclick=()=>{
    paused=!paused;
    motion.textContent=paused?'Play categories':'Pause categories';
  };

  function updateMotionControl(){
    const enabled=!reducedMotion.matches && rail.clientWidth>0;
    motion.hidden=!enabled;
    rail.classList.toggle('is-looping',enabled);
    if(!enabled) {
      for(const repeat of repeats.splice(0)) repeat.remove();
      period=0;
      return;
    }

    if(!repeats.length)appendRepeat();
    period=repeats[0].offsetLeft-originals[0].offsetLeft;
    if(!period)return;
    // Cover the viewport even when all original cards fit on screen.
    const required=Math.ceil(rail.clientWidth/period)*originals.length;
    while(repeats.length<required)appendRepeat();
    for(const repeat of repeats.splice(required))repeat.remove();
    position=rail.scrollLeft % period;
    rail.scrollLeft=position;
    lastScroll=rail.scrollLeft;
  }
  reducedMotion.addEventListener('change',updateMotionControl);
  new ResizeObserver(updateMotionControl).observe(rail);
  new IntersectionObserver(([entry])=>{visible=entry.isIntersecting}).observe(rail);
  updateMotionControl();

  function frame(now){
    const elapsed=Math.min(now-lastFrame,42);
    lastFrame=now;
    if(visible && period && !paused && !pointerActive && !document.hidden && !rail.matches(':hover,:focus-within')){
      if(rail.scrollLeft!==lastScroll)position=rail.scrollLeft;
      position=(position+elapsed*.033)%period;
      rail.scrollLeft=position;
      lastScroll=rail.scrollLeft;
    }
    requestAnimationFrame(frame);
  }
  requestAnimationFrame(frame);
}

function categoryCards(categories,previews) {
  const byCategory=new Map(previews.map(row=>[row.category_id,row]));
  if(!categories.length) return;
  $('collections').hidden=false;
  const rail=$('category-cards');
  for(const cat of categories) {
    const tile=button('',async()=>{
      filters.reset();
      search.value='';
      category.value=String(cat.id);
      clearTimeout(timer);
      const heading=$('shop-heading');
      heading.focus({preventScroll:true});
      $('shop').scrollIntoView();
      await refresh(1);
    },rail);
    tile.className='collection-card';
    tile.dataset.category=cat.id;
    tile.setAttribute('aria-pressed','false');
    const preview=node('div','',tile);
    preview.setAttribute('aria-hidden','true');
    photo(preview,byCategory.get(cat.id)||{});
    node('span',cat.name,tile);
  }
  if(rail.children.length>1)startCategoryMotion(rail);
}
async function load(){
  const session = await fetch('/api/auth/me', {credentials:'same-origin'});
  sessionTracker.observe(session);
  if (session.ok) {
    const account=await session.json();
    if(account.role==='admin' || account.role==='delivery_executive'){
      location.replace(account.role==='admin' ? '/admin' : '/delivery-executive');
      return;
    }
    shopper=account;
  }
  else if (session.status !== 401) throw Error('Unable to load your account');
  if(shopper)void orderPush.sync().catch(()=>{});
  const initialSequence=sequence;
  const initialQuery=params(1,currentPageSize()).toString();
  const [categories,brands,previews,wishlist,initialProducts]=await Promise.all([
    api('/categories'),api('/brands'),api('/category-previews').catch(()=>[]),
    shopper?api('/wishlist').catch(error=>{showToast(error.message,4500);return []}):[],
    api('/products?'+initialQuery).catch(()=>null)
  ]);
  for(const row of wishlist)savedProducts.add(row.ProductID);
  for(const cat of categories)option(category,cat.id,cat.name);
  categoryCards(categories,previews);
  for(const name of brands)option(brand,name,name);
  if(sequence===initialSequence)await refresh(1,initialProducts?{query:initialQuery,data:initialProducts}:undefined);
  else for(const heart of document.querySelectorAll('.wishlist-heart[data-product-id]'))updateWishlistHeart(heart,Number(heart.dataset.productId));
  const query = new URLSearchParams(location.search);
  const sharedProduct = query.get('product');
  if (/^[1-9][0-9]{0,18}$/.test(sharedProduct || '')) {
    try { await details(sharedProduct); }
    catch { showToast('This shared product is unavailable.',4500); }
  }
  await sync();
  if(query.get('checkout')==='1'){history.replaceState(null,'','/');await open();if(cart.length)await startCheckout()}
}
async function sync(){
  if (!shopper || guest.length) { showGuest(); return; }
  cart=(await api('/cart')).items;
  renderCart();
}
const additionMotion=matchMedia('(prefers-reduced-motion: reduce)');
let additionFrame=0;
let additionsPaused=false;
const additionVisibility=new IntersectionObserver(entries=>{
  const entry=entries[entries.length-1];
  const strip=entry.target;
  if(!strip.isConnected)return;
  cancelAnimationFrame(additionFrame);
  if(!entry.isIntersecting || additionMotion.matches)return;
  let direction=1;
  let position=strip.scrollLeft;
  let lastScroll=position;
  let previous=performance.now();
  function advance(now){
    const elapsed=Math.min(now-previous,50);
    previous=now;
    const end=strip.scrollWidth-strip.clientWidth;
    if(strip.scrollLeft!==lastScroll)position=strip.scrollLeft;
    if(end>0 && !additionsPaused && !strip.matches(':focus-within, :active, .hovered, .touching')){
      position=Math.max(0,Math.min(end,position+direction*elapsed*0.065));
      if(position>=end)direction=-1;
      if(position<=0)direction=1;
      strip.scrollLeft=position;
    }
    lastScroll=strip.scrollLeft;
    additionFrame=requestAnimationFrame(advance);
  }
  additionFrame=requestAnimationFrame(advance);
});
additionMotion.addEventListener('change',renderCart);

function renderCartExtras(count) {
  cancelAnimationFrame(additionFrame);
  additionVisibility.disconnect();
  $('cart-extras').hidden=!count;
  const extras=$('quick-adds');
  extras.replaceChildren();
  if(!count)return;
  $('cart-estimate').textContent=money(subtotalPaise());
  $('bill-count').textContent=count+(count===1?' item':' items');
  const savings=cart.reduce((sum,row)=>sum+Math.max(0,(row.product.mrp_paise||0)*row.quantity-row.subtotal_paise),0);
  $('cart-saving').hidden=!savings;
  $('cart-saving').textContent='You save '+money(savings)+' on this order';
  const inCart=new Set(cart.map(row=>row.product.id));
  const suggested=items.filter(product=>product.available && !inCart.has(product.id)).slice(0,6);
  if(!suggested.length)return;
  const heading=node('h3','Last minute additions',extras);
  const strip=node('div','',extras);
  strip.className='addition-strip';
  for(const product of suggested) {
    const card=node('article','',strip);
    photo(card,product);
    node('span',product.name,card);
    node('strong',money(product.price_paise),card);
    const plus=button('+',async()=>{
      plus.disabled=true;
      try {await add(product.id,product);}
      finally {plus.disabled=false;}
    },card);
    plus.setAttribute('aria-label','Add '+product.name+' to cart');
  }
  if(!additionMotion.matches && suggested.length>1){
    const toggle=button(additionsPaused?'Play':'Pause',()=>{
      additionsPaused=!additionsPaused;
      toggle.textContent=additionsPaused?'Play':'Pause';
    },heading);
    toggle.className='text-button';
    strip.onpointerenter=event=>{
      if(event.pointerType==='mouse')strip.classList.add('hovered');
    };
    strip.onpointerleave=()=>strip.classList.remove('hovered');
    strip.ontouchstart=()=>strip.classList.add('touching');
    strip.ontouchend=strip.ontouchcancel=()=>strip.classList.remove('touching');
    additionVisibility.observe(strip);
  }
}

function renderCart() {
  const count=cart.reduce((n,row)=>n+row.quantity,0);
  $('bag-count').textContent=count;
  $('floating-cart-count').textContent=count;
  $('floating-cart').hidden=!count;
  document.body.classList.toggle('has-cart',!!count);
  $('empty-bag').hidden=!!count;
  $('bag-summary').hidden=!count;
  renderCartExtras(count);
  $('subtotal').textContent=money(subtotalPaise());
  const list=$('bag-items');
  const focused=list.contains(document.activeElement) ? document.activeElement.dataset.cartAction : '';
  list.replaceChildren();
  for(const item of cart) {
    const {product,quantity}=item;
    const row=node('li','',list);
    row.className='bag-row';
    photo(row,product);
    const info=node('div','',row);
    node('strong',product.name,info).className='bag-item-name';
    node('small',money(item.subtotal_paise)+(item.available?'':' · Unavailable'),info);
    const remove=button('Remove',()=>change(product.id,0),info);
    remove.className='text-button bag-remove';
    remove.setAttribute('aria-label','Remove '+product.name);
    const controls=node('div','',row);
    controls.className='quantity';
    const less=button('−',()=>change(product.id,quantity-1),controls);
    less.setAttribute('aria-label','Decrease quantity of '+product.name);
    less.dataset.cartAction=product.id+'-less';
    node('span',quantity,controls);
    const more=button('+',()=>add(product.id,product),controls);
    more.setAttribute('aria-label','Increase quantity of '+product.name);
    more.dataset.cartAction=product.id+'-more';
    more.disabled=!item.available || quantity>=1000;
  }
  if(focused) list.querySelector('[data-cart-action="'+focused+'"]')?.focus();
}
async function change(id,q,product){
  if(q>1000) throw Error('Maximum quantity is 1000');
  if (!shopper || guest.length) {
    const row = guest.find(x=>x.product.id===id);
    if (!q) guest=guest.filter(x=>x.product.id!==id);
    else if(row) {row.quantity=q; delete row.owner; delete row.target;}
    else guest.push({product:product||items.find(p=>p.id===id),quantity:q});
    saveGuest();await sync();return;
  }
  await api('/cart/'+id,q?'PUT':'DELETE',q?{quantity:q}:undefined);await sync()}
async function add(id, product, quantity=1) {
  if(shopper && !guest.length) {
    await api('/cart/'+id+'/increment','POST',{quantity});
    await sync();
    return;
  }
  await change(id,(cart.find(row=>row.product.id===id)?.quantity||0)+quantity,product);
}
async function details(id) {
  const request=++detailRequest;
  const {product,images,available}=await api('/products/'+id);
  if(request!==detailRequest) return;
  const urls=images.map(image=>image.URL);
  current={...product,image:urls[0]};
  $('product-title').textContent=product.name;
  $('detail-category').textContent=product.category?.name||'';
  $('detail-description').textContent=product.description;
  $('detail-description').hidden=!product.description;
  $('detail-delivery').reset();
  $('detail-delivery-result').textContent='';
  const price=$('detail-price');
  price.replaceChildren();
  productPrice(price,product);
  $('detail-stock').textContent=available?'In stock':'Out of stock';
  const specs=$('detail-specs');
  specs.replaceChildren();
  for(const [title,value] of [['Brand',product.brand],['SKU',product.sku],['Expiry',product.expiry_date]]) {
    if(!value) continue;
    const field=node('div','',specs);
    node('dt',title,field);
    node('dd',value,field);
  }
  $('detail-wholesale').hidden=true;
  $('detail-reviews').hidden=true;
  $('detail-reviews').replaceChildren();
  const preview=$('detail-photo');
  const gallery=$('detail-gallery');
  gallery.replaceChildren();
  const thumbnails=[];
  const selectImage=index=>{
    preview.replaceChildren();
    photo(preview,{...product,image:urls[index]});
    thumbnails.forEach((thumb,n)=>thumb.setAttribute('aria-pressed',String(n===index)));
  };
  if(urls.length>1) {
    for(const [index,url] of urls.entries()) {
      const card=button('',()=>selectImage(index),gallery);
      card.className='detail-thumbnail';
      card.setAttribute('aria-label','Show photo '+(index+1));
      photo(card,{...product,image:url}).setAttribute('aria-hidden','true');
      thumbnails.push(card);
    }
  }
  selectImage(0);
  $('detail-quantity').value=1;
  $('detail-quantity').disabled=!available;
  $('detail-add').disabled=!available;
  $('detail-checkout').disabled=!available;
  if(!$('product-dialog').open) $('product-dialog').showModal();
  else $('product-dialog').scrollTop=0;

  api('/products/'+id+'/reviews').then(reviews=>{
    if(request!==detailRequest) return;
    const box=$('detail-reviews');
    if(!reviews.total) {
      node('p','No customer reviews yet',box);
    } else {
      const section=node('details','',box);
      node('summary',reviews.average_rating.toFixed(1)+' / 5 · '+reviews.total+' '+(reviews.total===1?'review':'reviews'),section);
      for(const item of reviews.items.slice(0,5)) {
        const row=node('div','',section);
        row.className='review-entry';
        node('strong',item.rating+' / 5 · Verified purchase',row);
        if(item.comment) node('p',item.comment,row);
      }
    }
    box.hidden=false;
  }).catch(()=>{});

  if(shopper?.wholesale_approved && shopper.customer_type==='wholesale') {
    try {
      const offer=await api('/products/'+id+'/wholesale');
      if(request===detailRequest && offer.eligible) {
        $('detail-wholesale').textContent='Wholesale: '+money(offer.price_paise)+' each for '+offer.min_quantity+' or more.';
        $('detail-wholesale').hidden=false;
      }
    } catch(error) { showToast(error.message,4500); }
  }
}
$('detail-share').onclick=()=>run(()=>shareProduct(current));
$('detail-delivery').onsubmit=async event=>{
  event.preventDefault();
  const pin=$('detail-pin').value.trim();
  const request=detailRequest;
  const result=$('detail-delivery-result');
  const submit=event.currentTarget.querySelector('button');
  submit.disabled=true;
  result.textContent='Checking delivery…';
  delete result.dataset.available;
  try {
    const delivery=await api('/delivery/'+encodeURIComponent(pin));
    if(request!==detailRequest) return;
    result.dataset.available=String(delivery.serviceable);
    result.textContent=delivery.serviceable
      ? 'Home delivery available. Delivery charges are shown at checkout.'
      : (delivery.message||'Home delivery is unavailable for this PIN.');
  } catch(error) {
    if(request===detailRequest) result.textContent=error.message;
  } finally { submit.disabled=false; }
};
function updateProgress(stage) {
  $('purchase-steps').hidden=stage==='confirmation';
  for(const item of $('purchase-steps').children) {
    if(item.dataset.step===stage) item.setAttribute('aria-current','step');
    else item.removeAttribute('aria-current');
  }
}
const checkoutBack=$('checkout-back');
function step(id,title) {
  $('bag-title').textContent=title;
  checkoutBack.hidden=id!=='checkout' && id!=='checkout-choice';
  if(!checkoutBack.hidden) {
    const label=checkoutStage==='payment'?'Back to delivery details':'Back to cart';
    checkoutBack.setAttribute('aria-label',label);
    checkoutBack.title=label;
  }
  for(const panel of ['bag-view','checkout-choice','checkout','confirmation']) $(panel).hidden=panel!==id;
  updateProgress(id==='checkout'?checkoutStage:id==='confirmation'?'confirmation':'cart');
  bag.scrollTop=0;
}
$('reveal-upi').onclick=()=>checkout.requestSubmit($('place-order'));
function updatePaymentButton() {
  if(checkoutStage==='delivery'){
    $('place-order').textContent='Continue to payment';
    return;
  }
  const method=checkout.elements.paymentMethod.value;
  const upi=method==='upi';
  $('place-order').textContent=method==='cash'?'Place order':'Pay '+$('checkout-total').textContent+' via '+onlinePaymentLabel(method);
  $('reveal-upi').disabled=!upi || $('place-order').disabled;
}

function checkoutStep(stage) {
  checkoutStage=stage;
  if(stage==='payment' && !guestCheckout)void loadAvailableCoupons();
  if(stage==='delivery' && !guestCheckout) $('customer-name').value=shopper.name?.trim()||'';
  $('checkout-delivery').hidden=stage!=='delivery';
  $('checkout-payment').hidden=stage!=='payment';
  $('checkout-error').textContent='';
  if(stage==='delivery')$('place-order').disabled=false;
  updatePaymentButton();
  $('guest-mobile-verified').hidden=stage!=='payment' || !guestCheckout || !guestVerification?.verified;
  step('checkout',stage==='delivery'?'Delivery details':'Payment');
  if(bag.open) $('bag-title').focus({preventScroll:true});
  if(stage==='delivery'){
    clearMobileError();
    if(!checkoutPhone.validity.valid)requestAnimationFrame(()=>{
      if(bag.open && !checkout.hidden && checkoutStage==='delivery')checkoutPhone.focus();
    });
  }
}
async function open() {
  await sync();
  step('bag-view','Your cart');
  if(!bag.open) bag.showModal();
}
async function addFromDetails(goToCheckout) {
  const quantity=$('detail-quantity');
  if(!quantity.reportValidity()) return;
  const product=current;
  $('detail-add').disabled=true;
  $('detail-checkout').disabled=true;
  try {
    await add(product.id,product,Number(quantity.value));
    $('product-dialog').close();
    await open();
    showToast('Added to cart');
    if(goToCheckout) await startCheckout();
  } finally {
    if(current.id===product.id) {
      $('detail-add').disabled=false;
      $('detail-checkout').disabled=false;
    }
  }
}
$('open-bag').onclick=()=>run(open);
$('floating-cart').onclick=()=>run(open);
$('detail-add').onclick=()=>run(()=>addFromDetails(false));
$('detail-checkout').onclick=()=>run(()=>addFromDetails(true));
for(const b of document.querySelectorAll('[data-close]'))b.onclick=()=>b.closest('dialog').close();
search.oninput=schedule;
search.onkeydown=event=>{
  if(event.key!=='Enter')return;
  event.preventDefault();
  clearTimeout(timer);
  refresh(1);
  $('shop-heading').focus({preventScroll:true});
  $('shop-heading').scrollIntoView({block:'start'});
};
const savedAddressSelect=$('checkout-saved-address');
const addressMode=checkout.elements.addressMode;
const addressLine=$('address-line'), addressTown=$('address-town'), addressPin=$('address-pin');
let accountAddresses=[], newAddressDraft;

function selectedSavedAddress() {
  if(addressMode.value!=='saved') return undefined;
  return accountAddresses.find(address=>String(address.id)===savedAddressSelect.value);
}

function updateAddressControls() {
  const saved=!!selectedSavedAddress();
  const homeDelivery=selectedFulfillment()==='delivery';
  savedAddressSelect.disabled=!saved;
  $('checkout-saved-address-label').hidden=!saved;
  $('checkout-address-note').textContent=saved
    ? 'Edit this address in My Account.'
    : guestCheckout ? ''
      : 'New addresses are saved when you continue to payment.';
  for(const field of [addressLine,addressTown,addressPin]) field.readOnly=saved;
  checkoutPhone.readOnly=saved && homeDelivery && /^[0-9]{10}$/.test(selectedSavedAddress().Phone);
}

function fillAddress(address) {
  addressLine.value=address?.Line||'';
  addressTown.value=address?.City||'';
  addressPin.value=address?.PostalCode||'';
  checkout.elements.latitude.value=address?.latitude||'';
  checkout.elements.longitude.value=address?.longitude||'';
  if(selectedFulfillment()==='delivery') {
    checkoutPhone.value=address?.Phone||shopper.phone||'';
    checkoutPhone.setCustomValidity('');
  }
  updateAddressControls();
}

function listSavedAddresses(id) {
  savedAddressSelect.replaceChildren();
  for(const address of accountAddresses)
    option(savedAddressSelect,String(address.id),address.Line+' · '+address.City+' '+address.PostalCode);
  savedAddressSelect.value=id==null?'':String(id);
  checkout.querySelector('[name=addressMode][value=saved]').disabled=!accountAddresses.length;
  addressMode.value=id==null?'new':'saved';
}

async function loadCheckoutAddresses() {
  accountAddresses=await api('/addresses');
  newAddressDraft=undefined;
  deliverySelection=undefined;
  listSavedAddresses(accountAddresses[0]?.id);
  fillAddress(selectedSavedAddress());
}

savedAddressSelect.addEventListener('change',()=>{
  fillAddress(selectedSavedAddress());
  updateFulfillment();
});

$('start-checkout').onclick=()=>run(startCheckout);
async function startCheckout() {
  if (!shopper) {
    step('checkout-choice','Choose how to check out');
    $('bag-title').focus({preventScroll:true});
    return;
  }
  if (guest.length) { try { await mergeGuest(); } finally { await sync(); } }
  if (!cart.length) return;
  if (cart.some(row=>!row.available)) throw Error('Remove unavailable items before checking out.');
  const [,options]=await Promise.all([loadCheckoutAddresses(),api('/checkout/options')]);
  upiAvailable=options.upi_available;
  razorpayAvailable=options.razorpay_available;
  if(!checkoutPhone.value.trim()) checkoutPhone.value=shopper.phone||'';
  checkoutStep('delivery');
  if(!bag.open) bag.showModal();
  await updateFulfillment();
}
$('guest-checkout').onclick=()=>run(async()=>{
  const choice=$('guest-checkout');
  choice.disabled=true;
  try {
    const options=await api('/guest/checkout/options');
    if(!bag.open || $('checkout-choice').hidden)return;
    if(!guestCheckout) {
      checkout.reset();
      accountAddresses=[];
      listSavedAddresses();
      appliedCoupon=null;
      addressTown.value=options.city||'Wardha';
      addressPin.value=options.postal_code||'442001';
    }
    guestCheckout=true;
    guestLocationOnly=options.location_only_available;
    guestDeliveryArea={city:options.city||'Wardha',postal_code:options.postal_code||'442001'};
    upiAvailable=options.upi_available;
    razorpayAvailable=options.razorpay_available;
    $('customer-name').readOnly=false;
    $('customer-name').required=true;
    $('checkout-address-choice').hidden=true;
    $('checkout-coupon-fields').hidden=true;
    $('checkout-offers').hidden=true;
    $('guest-sms-note').hidden=options.tracking_sms_available;
    $('guest-delivery-method').hidden=false;
    $('delivery-location').hidden=true;
    checkoutStep('delivery');
    void updateFulfillment();
  } finally {
    choice.disabled=false;
  }
});
$('change-delivery').onclick=()=>checkoutBack.click();
checkoutBack.onclick=()=>{
  if(!checkout.hidden && checkoutStage==='payment') {
    checkoutStep('delivery');
  } else {
    locationRequest++;
    step('bag-view','Your cart');
    $('bag-title').focus({preventScroll:true});
  }
};
$('edit-order').onclick=()=>bag.close();

function selectedFulfillment() {
  return checkout.elements.fulfillment.value;
}

let quoteSequence=0;
const addressFields=$('delivery-address');
const subtotalPaise=()=>cart.reduce((total,row)=>total+row.subtotal_paise,0);

function updateCheckoutTotals() {
  const subtotal=subtotalPaise();
  const percent=appliedCoupon?.percent||0;
  const eligible=subtotal>=(appliedCoupon?.minimum_subtotal_paise||0);
  const fixed=appliedCoupon?.fixed_discount_paise||0;
  const discount=eligible?(fixed?Math.min(subtotal,fixed):Math.floor(subtotal*percent/100)):0;
  $('checkout-subtotal').textContent=money(subtotal);
  $('discount-line').hidden=!appliedCoupon;
  for(const offer of $('available-coupons').querySelectorAll('.coupon-offer')){
    const selected=offer.dataset.code===appliedCoupon?.code;
    offer.setAttribute('aria-pressed',String(selected));
    offer.querySelector('.coupon-offer-action').textContent=selected?'Applied':'Apply';
  }
  $('checkout-discount').textContent='−'+money(discount);
  const total=checkoutDeliveryCharge===null ? null : subtotal-discount+checkoutDeliveryCharge;
  $('checkout-total').textContent=total===null?'Calculated at checkout':money(total);
  const upi=checkout.querySelector('[name=paymentMethod][value=upi]');
  $('upi-price').textContent=$('cash-price').textContent=total===null?'':money(total);
  $('upi-provider').textContent=razorpayAvailable?'Secure checkout by Razorpay':'Enter your UTR after payment';
  $('secure-gateway').hidden=!razorpayAvailable;
  for(const row of checkout.querySelectorAll('.gateway-choice')){
    row.hidden=!razorpayAvailable || total===0;
    row.querySelector('input').disabled=row.hidden;
    row.querySelector('strong').textContent=$('upi-price').textContent;
  }
  upi.disabled=!upiAvailable || total===0;
  $('upi-unavailable').hidden=upiAvailable || total===0;
  if(upi.disabled) checkout.elements.paymentMethod.value='cash';
  if(checkoutStage==='payment')updatePaymentButton();
  $('cash-label').textContent=total===0?'No payment due':selectedFulfillment()==='pickup'?'Cash at pickup':'Cash on delivery';
}

const couponInput=$('checkout-coupon');
const applyCoupon=$('apply-coupon');
let offerRequest=0;
async function loadAvailableCoupons() {
  const request=++offerRequest;
  const section=$('checkout-offers');
  const list=$('available-coupons');
  section.hidden=true;
  list.replaceChildren();
  try {
    const coupons=await api('/checkout/coupons');
    if(request!==offerRequest || checkoutStage!=='payment' || !bag.open || checkout.hidden)return;
    const subtotal=subtotalPaise();
    for(const coupon of coupons){
      const savings=coupon.DiscountPaise?Math.min(coupon.DiscountPaise,subtotal):Math.floor(subtotal*coupon.DiscountPercent/100);
      if(savings<=0)continue;
      const choice=button('',()=>{
        if(applyCoupon.disabled || appliedCoupon?.code===coupon.Code)return;
        couponInput.value=coupon.Code;
        couponInput.dispatchEvent(new Event('input'));
        return checkCoupon();
      },list);
      choice.className='coupon-offer';
      choice.dataset.code=coupon.Code;
      elOffer(choice,coupon.Code,savings);
    }
    section.hidden=!list.children.length;
    updateCheckoutTotals();
  } catch {
    // Manual coupon entry stays available if offers cannot be loaded.
  }
}

function elOffer(choice,code,savings) {
  node('strong',code,choice).className='coupon-offer-code';
  node('span','Save '+money(savings)+' on this order',choice).className='coupon-offer-saving';
  node('span','Apply',choice).className='coupon-offer-action';
}
async function checkCoupon() {
  const code=couponInput.value.trim();
  const status=$('coupon-result');
  if(!code) {status.textContent='Enter a coupon code.';return;}
  applyCoupon.disabled=true;
  status.textContent='Checking coupon…';
  try {
    const coupon=await api('/checkout/coupon','POST',{code});
    if(couponInput.value.trim()!==code) return;
    appliedCoupon=coupon;
    couponInput.value=coupon.code;
    status.textContent=(coupon.fixed_discount_paise?money(coupon.discount_paise)+' off':coupon.percent+'% off')+' applied';
    updateCheckoutTotals();
  } catch(error) {
    if(couponInput.value.trim()===code) status.textContent=error.message;
  } finally { applyCoupon.disabled=false; }
}
couponInput.addEventListener('input',()=>{
  appliedCoupon=null;
  $('coupon-result').textContent='';
  updateCheckoutTotals();
});
couponInput.addEventListener('keydown',event=>{
  if(event.key==='Enter') {event.preventDefault();if(!applyCoupon.disabled) checkCoupon();}
});
applyCoupon.onclick=checkCoupon;

function quotePath(address, coordinates) {
  const query=new URLSearchParams({city:address.city});
  if (coordinates.latitude!==undefined) query.set('latitude',coordinates.latitude);
  if (coordinates.longitude!==undefined) query.set('longitude',coordinates.longitude);
  return '/delivery/'+encodeURIComponent(address.postal_code)+'?'+query;
}

function deliveryCoordinates() {
  if(guestCheckout && guestDeliveryMethod==='address')return {};
  const {latitude,longitude}=checkout.elements;
  if(latitude.value==='' && longitude.value==='') return {};
  if(latitude.value==='' || longitude.value==='' || !latitude.checkValidity() || !longitude.checkValidity())
    throw Error('Enter both valid coordinates or leave both blank.');
  return {latitude:Number(latitude.value),longitude:Number(longitude.value)};
}

function deliveryAreaInputs() {
  return guestCheckout && guestDeliveryMethod==='location' ? guestDeliveryArea : {
    city:addressTown.value.trim(),postal_code:addressPin.value.trim()
  };
}

async function updateFulfillment() {
  const sequence=++quoteSequence;
  const pickup=selectedFulfillment()==='pickup';
  addressFields.hidden=pickup;
  addressFields.disabled=pickup;
  const locationMode=guestCheckout && guestDeliveryMethod==='location';
  $('delivery-address-inputs').hidden=locationMode;
  for(const field of [addressLine,addressTown,addressPin]) {
    field.disabled=locationMode;
    field.required=!locationMode;
  }
  $('guest-enter-address').setAttribute('aria-pressed',String(!locationMode));
  $('guest-use-location').setAttribute('aria-pressed',String(locationMode));
  $('guest-location-status').hidden=!locationMode;
  updateAddressControls();
  $('pickup-note').hidden=!pickup;
  $('delivery-availability').hidden=pickup;
  $('checkout-error').textContent='';
  $('delivery-fee').textContent=pickup?'Free pickup':'Enter your city and PIN';
  checkoutDeliveryCharge=pickup?0:null;
  updateCheckoutTotals();
  if(pickup) {
    try {
      const pickupInfo=await api(guestCheckout?'/guest/pickup':'/pickup');
      if(sequence!==quoteSequence) return false;
      $('pickup-address').textContent=pickupInfo.address;
      const link=$('pickup-map');
      link.hidden=!pickupInfo.maps_url;
      if(pickupInfo.maps_url) link.href=pickupInfo.maps_url;
    } catch {
      $('pickup-map').hidden=true;
    }
    return sequence===quoteSequence;
  }
  const address=deliveryAreaInputs();
  if(!address.city || !/^[1-9][0-9]{5}$/.test(address.postal_code)) return false;
  try {
    const quote=await api(quotePath(address,deliveryCoordinates()));
    if(sequence!==quoteSequence) return false;
    if(!quote.serviceable) {
      $('delivery-fee').textContent='Unavailable';
      $('checkout-error').textContent=quote.message || 'Delivery is unavailable for this address.';
      return false;
    }
    const subtotal=subtotalPaise();
    const charge=quote.free_delivery_above_paise>0 && subtotal>=quote.free_delivery_above_paise ? 0 : quote.charge_paise;
    $('delivery-fee').textContent=(charge===0?'Free delivery':money(charge))+(quote.distance_meters?' · '+(quote.distance_meters/1000).toFixed(1)+' km':'');
    checkoutDeliveryCharge=charge;
    updateCheckoutTotals();
    if(quote.minimum_order_paise>subtotal) {
      $('checkout-error').textContent='Home delivery requires an order of at least '+money(quote.minimum_order_paise)+'. Shop pickup is available.';
      return false;
    }
    return true;
  } catch(error) {
    if(sequence===quoteSequence)$('checkout-error').textContent=error.message;
    return false;
  }
}

checkout.addEventListener('input',event=>{
  if(checkoutStage==='delivery' && ['addressPin','addressTown','addressLine','customerPhone','latitude','longitude'].includes(event.target.name)) quoteSequence++;
});
checkout.addEventListener('change',event=>{
  const field=event.target.name;
  if(field==='addressMode') {
    if(addressMode.value==='saved') {
      newAddressDraft={
        Line:addressLine.value, City:addressTown.value, PostalCode:addressPin.value,
        Phone:checkoutPhone.value, latitude:checkout.elements.latitude.value,
        longitude:checkout.elements.longitude.value
      };
      if(!savedAddressSelect.value && accountAddresses.length)
        savedAddressSelect.value=String(accountAddresses[0].id);
      fillAddress(selectedSavedAddress());
    } else {
      fillAddress(newAddressDraft);
    }
    updateFulfillment();
    return;
  }
  if(field==='fulfillment' && selectedFulfillment()==='delivery') {
    const saved=selectedSavedAddress();
    if(saved) {
      checkoutPhone.value=saved.Phone;
      checkoutPhone.setCustomValidity('');
    }
  }
  if(!guestCheckout && ['addressPin','addressTown','addressLine'].includes(field)) {
    checkout.elements.latitude.value='';
    checkout.elements.longitude.value='';
  }
  if(['fulfillment','addressPin','addressTown','addressLine','latitude','longitude'].includes(field)) updateFulfillment();
});
function requestDeliveryLocation() {
  const request=++locationRequest;
  const status=$(guestCheckout?'guest-location-status':'delivery-location-status');
  if(guestCheckout && !guestLocationOnly) {
    status.textContent='Location delivery is unavailable. Choose Enter your address.';
    return;
  }
  if(!navigator.geolocation || !window.isSecureContext) {
    status.textContent=guestCheckout?'Current location needs a secure connection. Choose Enter your address.':'Current location needs a secure connection. Enter your address or coordinates manually.';
    return;
  }
  status.textContent='Getting your location…';
  navigator.geolocation.getCurrentPosition(({coords})=>{
    if(request!==locationRequest || !bag.open || checkout.hidden || checkoutStage!=='delivery' || selectedFulfillment()!=='delivery') return;
    checkout.elements.latitude.value=coords.latitude;
    checkout.elements.longitude.value=coords.longitude;
    status.textContent='Delivery location added.';
    updateFulfillment();
  },()=>{
    if(request===locationRequest) status.textContent=guestCheckout?'Location unavailable. Allow location access and try again, or enter your address.':'Location unavailable. Enter your delivery address or add coordinates manually.';
  },{timeout:15000,enableHighAccuracy:true,maximumAge:0});
}
$('locate-delivery').onclick=requestDeliveryLocation;
$('guest-enter-address').onclick=()=>{
  guestDeliveryMethod='address';
  locationRequest++;
  checkout.elements.latitude.value='';
  checkout.elements.longitude.value='';
  void updateFulfillment();
  addressLine.focus();
};
$('guest-use-location').onclick=()=>{
  guestDeliveryMethod='location';
  void updateFulfillment();
  requestDeliveryLocation();
};

function checkoutContact() {
  const name=guestCheckout?$('customer-name').value.trim():shopper.name?.trim()||'';
  const phone=checkoutPhone.value;
  if(!name) {
    $('checkout-error').textContent=guestCheckout?'Enter your full name.':'Add your full name in My Account before checking out.';
    return null;
  }
  if(!/^[0-9]{10}$/.test(phone)) {
    showMobileError();
    return null;
  }
  return {recipient:name,phone};
}

async function continueToPayment() {
  const contact=checkoutContact();
  if(!contact) return;
  const pickup=selectedFulfillment()==='pickup';
  const saved=pickup?undefined:selectedSavedAddress();
  const locationMode=guestCheckout && guestDeliveryMethod==='location';
  const address={
    ...contact, line:locationMode?'':addressLine.value.trim(), ...deliveryAreaInputs()
  };
  const coordinates=pickup?{}:deliveryCoordinates();
  if(!pickup && !address.line && !(guestCheckout && guestLocationOnly && coordinates.latitude!==undefined)) {
    $('checkout-error').textContent=locationMode?'Share your current location or choose Enter your address.':'Enter your street address.';
    (locationMode?$('guest-use-location'):addressLine).focus();
    return;
  }
  const quote=updateFulfillment();
  const sequence=quoteSequence;
  if(!await quote || sequence!==quoteSequence || !bag.open || checkout.hidden) return;
  let addressID=saved?.id;
  if(!guestCheckout && !pickup && !addressID) {
    const created=await api('/addresses','POST',address);
    addressID=created.id;
    if(sequence!==quoteSequence || !bag.open || checkout.hidden) return;
    accountAddresses=[created,...accountAddresses.filter(row=>row.id!==created.id)];
    newAddressDraft=undefined;
    listSavedAddresses(addressID);
    updateAddressControls();
  }
  deliverySelection=pickup?undefined:{...(guestCheckout?address:{address_id:addressID}),...coordinates};
  $('fulfillment-summary').textContent=pickup
    ? 'Shop pickup · '+$('pickup-address').textContent
    : 'Deliver to '+contact.recipient+' · '+(address.line||'Shared map location')+', '+address.city+' '+address.postal_code;
  checkoutStep('payment');
  if(guestCheckout) {
    if(guestVerification?.phone!==contact.phone) {
      guestVerification={phone:contact.phone,key:newCheckoutKey(),verified:false,retryAt:0};
    }
    if(!guestVerification.verified) openGuestOTP();
    else showVerifiedMobile();
  }
}
const checkoutPhone=$('customer-phone');
const checkoutMobileError=$('checkout-mobile-error');
function clearMobileError(){
  checkoutMobileError.hidden=true;
  checkoutPhone.removeAttribute('aria-invalid');
}
function showMobileError(){
  if(checkoutStage!=='delivery')checkoutStep('delivery');
  checkoutPhone.readOnly=false;
  checkoutMobileError.textContent=checkoutPhone.value?'Enter a valid 10-digit mobile number.':'Enter your mobile number.';
  checkoutMobileError.hidden=false;
  checkoutPhone.setAttribute('aria-invalid','true');
  checkoutPhone.focus();
}
checkout.addEventListener('invalid',event=>{
  if(/^[0-9]{10}$/.test(checkoutPhone.value))return;
  event.preventDefault();
  showMobileError();
},true);
checkoutPhone.addEventListener('input',()=>{
  clearMobileError();
  checkoutPhone.value=checkoutPhone.value.replace(/[^0-9]/g,'').slice(0,10);
  checkoutPhone.setCustomValidity('');
});

const guestOTPDialog=$('guest-order-otp');
const guestOTPCode=$('guest-otp-code');
const guestOTPStatus=$('guest-otp-status');
const guestOTPVerify=$('guest-otp-verify');
const guestOTPResend=$('guest-otp-resend');
const guestOTPEdit=$('guest-otp-edit-number');
const guestOTPForm=$('guest-otp-form');
const guestNumberForm=$('guest-otp-number-form');
const guestNewPhone=$('guest-otp-new-phone');

function newCheckoutKey() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)),b=>b.toString(16).padStart(2,'0')).join('');
}

function guestOTPMessage(message,error=false) {
  guestOTPStatus.textContent=message;
  guestOTPStatus.dataset.error=String(error);
}

function updateGuestOTPControls() {
  const state=guestVerification;
  const seconds=Math.max(0,Math.ceil(((state?.retryAt||0)-Date.now())/1000));
  guestOTPCode.readOnly=!!(state?.sending || state?.verifying || !state?.sent);
  guestOTPResend.disabled=!!(state?.sending || state?.verifying || seconds);
  guestOTPResend.textContent=seconds?'Resend OTP in '+seconds+'s':'Resend OTP';
  guestOTPVerify.disabled=!!(state?.sending || state?.verifying || !state?.sent);
  guestOTPEdit.disabled=!!(state?.sending || state?.verifying);
}

function showGuestNumberEditor(editing) {
  guestNumberForm.hidden=!editing;
  guestOTPForm.hidden=editing;
  guestOTPEdit.hidden=editing;
  if(editing) {
    guestNewPhone.value=guestVerification.phone;
    guestNewPhone.focus();
    guestNewPhone.select();
  }
}

function showVerifiedMobile() {
  const message=$('guest-mobile-verified');
  message.textContent='Mobile verified: +91 '+guestVerification.phone;
  message.hidden=false;
}

function finishGuestVerification(state) {
  if(guestVerification!==state)return;
  state.verified=true;
  showVerifiedMobile();
  $('place-order').disabled=false;
  updatePaymentButton();
  if(guestOTPDialog.open)guestOTPDialog.close();
}

async function requestGuestOTP() {
  const state=guestVerification;
  if(!state || state.verifying || state.sending || Date.now()<state.retryAt)return;
  state.sending=true;
  guestOTPResend.classList.remove('otp-retry');
  state.sent=false;
  state.retryAt=Date.now()+60000;
  guestOTPCode.value='';
  guestOTPMessage('Sending your order confirmation OTP…');
  updateGuestOTPControls();
  try {
    const result=await api('/guest/checkout/otp/request','POST',{phone:state.phone,idempotency_key:state.key});
    if(guestVerification!==state)return;
    if(result?.verified_until) { finishGuestVerification(state); return; }
    if(!result?.expires_at) throw Error('Order verification is temporarily unavailable. Please try again or contact Beauty Hub.');
    state.sent=true;
    guestOTPCode.readOnly=false;
    guestOTPMessage('OTP sent. Enter the 4-digit code within 5 minutes.');
    if(guestOTPDialog.open)guestOTPCode.focus();
  } catch(error) {
    if(guestVerification===state)guestOTPMessage(error.message,true);
  } finally {
    state.sending=false;
    if(guestVerification===state)updateGuestOTPControls();
  }
}

function openGuestOTP() {
  if(guestOTPDialog.open)return;
  $('guest-mobile-verified').hidden=true;
  $('place-order').disabled=true;
  $('guest-otp-phone').textContent='+91 '+guestVerification.phone;
  showGuestNumberEditor(false);
  guestOTPCode.value='';
  guestOTPMessage(guestVerification.sent?'Enter the OTP from your SMS or request a new code.':'Request an OTP to confirm your mobile number.');
  guestOTPDialog.showModal();
  updateGuestOTPControls();
  clearInterval(guestOTPTimer);
  guestOTPTimer=setInterval(updateGuestOTPControls,1000);
  if(!guestVerification.sent && !guestVerification.sending)void requestGuestOTP();
}

guestOTPCode.addEventListener('input',()=>{
  guestOTPCode.value=guestOTPCode.value.replace(/[^0-9]/g,'').slice(0,4);
  if(guestOTPCode.value.length===4 && !guestOTPVerify.disabled)guestOTPForm.requestSubmit();
});
guestOTPEdit.onclick=()=>showGuestNumberEditor(true);
$('guest-otp-cancel-edit').onclick=()=>{
  showGuestNumberEditor(false);
  guestOTPEdit.focus();
};
guestNewPhone.addEventListener('input',()=>{
  guestNewPhone.value=guestNewPhone.value.replace(/[^0-9]/g,'').slice(0,10);
});
guestNumberForm.onsubmit=event=>{
  event.preventDefault();
  const phone=guestNewPhone.value;
  if(!guestNumberForm.reportValidity())return;
  if(phone===guestVerification.phone) {
    showGuestNumberEditor(false);
    guestOTPCode.focus();
    return;
  }
  guestVerification={phone,key:newCheckoutKey(),verified:false,retryAt:0};
  checkoutPhone.value=phone;
  checkoutPhone.setCustomValidity('');
  if(deliverySelection) deliverySelection.phone=phone;
  $('guest-otp-phone').textContent='+91 '+phone;
  $('guest-mobile-verified').hidden=true;
  $('place-order').disabled=true;
  showGuestNumberEditor(false);
  void requestGuestOTP();
};
$('guest-otp-cancel').onclick=()=>guestOTPDialog.close();
guestOTPResend.onclick=()=>void requestGuestOTP();
guestOTPDialog.addEventListener('close',()=>{
  clearInterval(guestOTPTimer);
  if(!guestVerification?.verified && bag.open && checkoutStage==='payment')checkoutStep('delivery');
});
$('guest-otp-form').onsubmit=async event=>{
  event.preventDefault();
  const state=guestVerification;
  if(!state || !state.sent || state.sending || state.verifying || guestOTPCode.value.length!==4)return;
  state.verifying=true;
  guestOTPMessage('Verifying OTP…');
  updateGuestOTPControls();
  try {
    const result=await api('/guest/checkout/otp/verify','POST',{phone:state.phone,idempotency_key:state.key,code:guestOTPCode.value});
    if(!result?.verified_until)throw Error('Unable to verify your mobile number. Please try again.');
    if(guestVerification===state)finishGuestVerification(state);
  } catch(error) {
    if(guestVerification===state){
      guestOTPMessage(error.message,true);
      guestOTPCode.value='';
      guestOTPCode.readOnly=false;
      guestOTPCode.focus();
      guestOTPResend.classList.add('otp-retry');
    }
  } finally {
    state.verifying=false;
    if(guestVerification===state)updateGuestOTPControls();
  }
};

let suspendedCheckoutClose=0;
let razorpayBagSuspended=false;
async function showOrderPayment(order,autoOpen) {
  const box=node('div','',$('confirmation'));
  box.id='live-payment';
  $('order-message').after(box);
  const path=(guestCheckout?'/guest':'')+'/orders/'+order.id+'/payment';
  const lifecycle={
    autoOpen,
    beforeOpen:()=>{
      if(bag.open){razorpayBagSuspended=true;suspendedCheckoutClose++;bag.close();}
    },
    afterClose:()=>{
      if(razorpayBagSuspended){razorpayBagSuspended=false;if(!bag.open)bag.showModal();}
    },
    cancel:async()=>{
      await api(path.replace(/payment$/,'cancel'),'POST',{});
      sessionStorage.removeItem('bh-pending-'+order.id);
      step('bag-view','Your cart');
      void sync().catch(()=>{});
      $('live-payment')?.remove();
      placed=false;
      guestCheckout=false;
      checkout.reset();
      appliedCoupon=null;
    },
    onSubmitted:()=>{
      $('order-message').textContent='Checkout #'+order.id+' · Waiting for payment verification';
      if(guestCheckout)$('whatsapp-order').textContent='Track payment with mobile number';
      step('confirmation','Reference saved');
    },
    onReferenceRejected:()=>{
      $('order-message').textContent='Checkout #'+order.id+' · Please check your UPI reference.';
      step('confirmation','Check reference');
    },
    onPaid:details=>{
      const cancelled=['cancelled','payment_expired'].includes(details.order_status);
      $('order-message').textContent=cancelled
        ? 'Payment received for expired checkout #'+order.id+'. No order was placed.'
        : 'Your Beauty Hub order #'+order.id+' has been successfully placed.\n'+money(order.TotalPaise)+(order.Fulfillment==='pickup'?' · Shop pickup':' · Home delivery');
      if(!cancelled){
        if(guestCheckout)guest=JSON.parse(sessionStorage.getItem(guestKey)||'[]');
        void sync().catch(()=>{});
      }
      if(details.invoice){
        const preview=$('checkout-order-invoice');
        preview.replaceChildren();preview.hidden=false;
        renderBeautyInvoice(details.invoice,preview);
      }
      $('guest-handover-sms-note').hidden=cancelled||!guestCheckout||order.Fulfillment!=='delivery';
      if(!cancelled && guestCheckout)$('whatsapp-order').textContent='Track order with mobile number';
      step('confirmation',cancelled?'Payment received':'Order successful');
    },
  };
  await showUPIPaymentStatus(box,()=>api(path),reference=>api(path+'/reference','POST',{reference}),razorpayPaymentActions(api,path,lifecycle));
}

async function updateOrderPushOption() {
  const option=$('order-push-option');
  $('order-push-opt-in').checked=false;
  $('order-push-status').hidden=true;
  option.hidden=true;
  const enabled=await orderPush.sync().catch(()=>false);
  option.hidden=!placed || enabled;
}
$('order-push-opt-in').addEventListener('change',async event=>{
  const choice=event.currentTarget;
  const status=$('order-push-status');
  if(!choice.checked)return;
  choice.disabled=true;
  status.hidden=false;
  try{
    if(!await orderPush.ask() || !await orderPush.sync()){
      choice.checked=false;
      status.textContent='Notifications are currently off.';
      return;
    }
    status.textContent='Order notifications are on for this device.';
  }catch(error){
    choice.checked=false;
    status.textContent=error.message;
  }finally{
    choice.disabled=false;
  }
});

checkout.addEventListener('change',event=>{
  if(event.target.name==='paymentMethod')updatePaymentButton();
});
checkout.onsubmit=async event=>{
  event.preventDefault();
  const submit=$('place-order');
  if(placed || submit.disabled) return;
  submit.disabled=true;
  $('reveal-upi').disabled=true;
  checkoutBack.disabled=true;
  const error=$('checkout-error');
  error.textContent='';
  try {
    if(checkoutStage==='delivery') {
      await continueToPayment();
      return;
    }
    if(!guestCheckout && couponInput.value.trim() && !appliedCoupon) {
      $('coupon-result').textContent='Apply this coupon or clear the code to continue.';
      couponInput.focus();
      return;
    }
    const contact=checkoutContact();
    if(!contact) return;
    if(guestCheckout && (!guestVerification?.verified || guestVerification.phone!==contact.phone)) {
      if(guestVerification?.phone!==contact.phone)guestVerification={phone:contact.phone,key:newCheckoutKey(),verified:false,retryAt:0};
      openGuestOTP();
      return;
    }
    const fulfillment=selectedFulfillment();
    const payload={fulfillment,...contact,coupon:appliedCoupon?.code||''};
    if(fulfillment==='delivery') {
      if(!deliverySelection || (!guestCheckout && !deliverySelection.address_id)) throw Error('Go back and choose a delivery address.');
      Object.assign(payload,deliverySelection);
    }
    key=guestCheckout?guestVerification.key:key||newCheckoutKey();
    const selected=checkout.elements.paymentMethod.value;
    const method=selected==='cash'?'cod':selected;
    if(guestCheckout)payload.items=cart.map(({product,quantity})=>({product_id:product.id,quantity}));
    const order=await api(guestCheckout?'/guest/checkout':'/checkout','POST',{...payload,method,idempotency_key:key});
    if(guestCheckout) {
      guestVerification=null;
    }
    placed=true;
    key=null;
    const closed=['cancelled','payment_expired'].includes(order.Status);
    const savedMethod=order.payment_method || (['awaiting_payment','payment_expired'].includes(order.Status)?'upi':method);
    const switched=savedMethod!==method && order.TotalPaise>0;
    const awaitsPayment=savedMethod!=='cod' && order.TotalPaise>0 && !closed;
    if(guestCheckout && !closed){
      if(awaitsPayment)sessionStorage.setItem('bh-pending-'+order.id,JSON.stringify(payload.items));
      else {guest=[];saveGuest();}
    }
    const resumed=switched?'Your earlier checkout used '+(savedMethod==='cod'?'cash':onlinePaymentLabel(savedMethod))+'. ':'';
    $('checkout-thanks').hidden=closed || awaitsPayment;
    step('confirmation',closed?'Checkout closed':awaitsPayment?'Complete payment':'Order placed');
    $('order-push-option').hidden=true;
    if(!guestCheckout)void updateOrderPushOption();
    let confirmation='Your Beauty Hub order #'+order.id+' has been placed.';
    if(closed)confirmation='Checkout #'+order.id+' has closed.';
    else if(awaitsPayment)confirmation=onlinePaymentLabel(savedMethod)+' checkout #'+order.id;
    $('order-message').textContent=resumed+confirmation+'\n'+money(order.TotalPaise)+(order.Fulfillment==='pickup'?' · Shop pickup':' · Home delivery');
    const invoicePreview=$('checkout-order-invoice');
    invoicePreview.replaceChildren();
    invoicePreview.hidden=closed||awaitsPayment||!order.invoice;
    if(!closed&&!awaitsPayment&&order.invoice)renderBeautyInvoice(order.invoice,invoicePreview);
    const handoverNote=$('guest-handover-sms-note');
    handoverNote.hidden=closed || awaitsPayment || !guestCheckout || order.Fulfillment!=='delivery';
    handoverNote.textContent=$('guest-sms-note').hidden
      ? 'You’ll receive your Delivery OTP when the delivery executive requests it at handover.'
      : 'SMS is temporarily unavailable. Keep your order number and contact Beauty Hub for updates.';
    $('whatsapp-order').href=guestCheckout?'/login?view=track-order&order='+order.id:'/account?view=orders';
    $('whatsapp-order').textContent=guestCheckout?(awaitsPayment?'Resume payment with mobile number':'Track order with mobile number'):'My orders';
    $('whatsapp-order').removeAttribute('target');
    if(awaitsPayment || (closed && savedMethod!=='cod'))await showOrderPayment(order,!switched && !closed);
    await sync();
  } catch (failure) {
    if(failure.code==='mobile_required'){showMobileError();return;}
    if(failure.code==='guest_otp_required' && guestCheckout && guestVerification) {
      guestVerification.verified=false;
      guestVerification.sent=false;
      guestVerification.retryAt=0;
      openGuestOTP();
      return;
    }
    if(failure.code==='upi_unavailable') {upiAvailable=false;updateCheckoutTotals();}
    if(failure.code==='coupon_unavailable') {
      appliedCoupon=null;
      updateCheckoutTotals();
      $('coupon-result').textContent=failure.message;
      couponInput.focus();
      return;
    }
    if (!placed) error.textContent=failure.message;
  } finally {
    submit.disabled=guestCheckout && checkoutStage==='payment' && !guestVerification?.verified && !placed;
    checkoutBack.disabled=false;
    updatePaymentButton();
  }
};
function isCartBackdrop(event) {
  if(event.target!==bag)return false;
  const bounds=bag.getBoundingClientRect();
  return event.clientX<bounds.left || event.clientX>=bounds.right ||
    event.clientY<bounds.top || event.clientY>=bounds.bottom;
}
let pressedCartBackdrop=false;
bag.addEventListener('pointerdown',event=>{
  pressedCartBackdrop=isCartBackdrop(event);
});
bag.addEventListener('pointercancel',()=>{pressedCartBackdrop=false;});
bag.addEventListener('click',event=>{
  const dismiss=pressedCartBackdrop && isCartBackdrop(event);
  pressedCartBackdrop=false;
  if(dismiss && !$('place-order').disabled)bag.close();
});
bag.addEventListener('close',()=>{
  if(suspendedCheckoutClose>0){suspendedCheckoutClose--;return;}
  pressedCartBackdrop=false;
  locationRequest++;
  if(!placed) return;
  placed=false;
  if(guestCheckout) {
    guestCheckout=false;
    guestDeliveryMethod='address';
  }
  checkout.reset();
  appliedCoupon=null;
  $('coupon-result').textContent='';
  checkoutPhone.setCustomValidity('');
  $('live-payment')?.remove();
});
const account=$('header-account');
await run(load);
if(shopper?.role==='customer') {
  account.href='/account';
  account.textContent='My account';
  const updates=node('a','Notifications',document.querySelector('.header nav'));
  updates.href='/account?view=notifications';
  const updateCount=async()=>{
    if(document.hidden) return;
    try {
      const result=await api('/notifications?count_only=true');
      updates.textContent=result.unread?'Notifications ('+result.unread+')':'Notifications';
    } catch { /* keep the notifications link available */ }
  };
  updateCount();
  setInterval(updateCount,60000);
  document.addEventListener('visibilitychange',updateCount);
  window.addEventListener('pageshow',updateCount);
  window.addEventListener('storage',event=>{
    if(event.key==='beauty-hub-notification-update')updateCount();
  });
}
})();
