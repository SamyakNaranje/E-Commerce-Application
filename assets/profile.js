'use strict';

const avatarSymbols={male:'👨',female:'👩'};
const profileImagePrefix='data:image/jpeg;base64,';

function showProfileAvatar(target, avatar, photo, name) {
  target.replaceChildren();
  if (photo?.startsWith(profileImagePrefix)) {
    const image=el('img','',target);
    image.src=photo;
    image.alt=name+' profile photo';
  } else {
    target.textContent=avatarSymbols[avatar] || name.trim().charAt(0).toUpperCase() || '●';
  }
}

const signupAvatar=document.getElementById('register-avatar');
signupAvatar.addEventListener('change',()=>{
  showProfileAvatar(document.getElementById('register-avatar-preview'),signupAvatar.value,'','');
});

async function prepareProfilePhoto(file) {
  let bitmap;
  try { bitmap=await createImageBitmap(file); }
  catch { throw Error('Choose a valid JPEG, PNG or WebP image.'); }
  try {
    const canvas=document.createElement('canvas');
    const scale=Math.min(1,480/Math.max(bitmap.width,bitmap.height));
    canvas.width=Math.max(1,Math.round(bitmap.width*scale));
    canvas.height=Math.max(1,Math.round(bitmap.height*scale));
    const context=canvas.getContext('2d');
    context.fillStyle='white';
    context.fillRect(0,0,canvas.width,canvas.height);
    context.drawImage(bitmap,0,0,canvas.width,canvas.height);
    for (const quality of [0.82,0.7,0.55,0.4,0.25]) {
      const photo=canvas.toDataURL('image/jpeg',quality);
      if (photo.startsWith(profileImagePrefix) && (photo.length-profileImagePrefix.length)*0.75<280000) return photo;
    }
    throw Error('This photo could not be compressed under 300 KB. Choose another image.');
  } finally { bitmap.close(); }
}


function orderStatusLabel(status, fulfillment) {
  if(fulfillment==='pickup' && status==='packed') return 'Ready for pickup';
  if(fulfillment==='pickup' && status==='delivered') return 'Collected';
  if(status==='awaiting_payment') return 'Awaiting payment';
  if(status==='payment_expired') return 'Payment expired';
  if(status==='shipped') return 'Dispatched';
  if(status==='packed') return 'Packed · Ready for dispatch';
  return status.replaceAll('_',' ');
}

function orderSummary(order, parent) {
  const row = el('article', '', parent);
  const reservation=['awaiting_payment','payment_expired'].includes(order.Status);
  el('strong', (reservation?'Checkout #':'Order #')+order.id+' · '+money(order.TotalPaise), row);
  el('p', new Date(order.placed_at || order.created_at).toLocaleDateString('en-IN')+' · '+orderStatusLabel(order.Status,order.Fulfillment)+' · '+(order.Fulfillment==='pickup'?'Shop pickup':'Home delivery'), row);
  if(order.payment_status) el('p','Payment · '+orderStatusLabel(order.payment_status),row);
  if (order.Items?.length) {
    const list=el('ul','',row);
    for (const item of order.Items) el('li',item.ProductName+' × '+item.Quantity,list);
  }
  return row;
}

function editProfile(card, currentPhoto) {
  if(card.querySelector('form')) return;
  const editor=el('form','',card);
  editor.className='profile-editor';
  const name=el('input','',el('label','Full name',editor));
  Object.assign(name,{required:true,maxLength:120,autocomplete:'name',value:user.name});
  const phone=el('input','',el('label','Mobile number',editor));
  Object.assign(phone,{type:'tel',inputMode:'numeric',pattern:'[0-9]{10}',minLength:10,maxLength:10,autocomplete:'tel-national',placeholder:'10-digit mobile number',value:user.phone||''});
  const avatar=el('select','',el('label','Demo profile picture',editor));
  for(const [value,label] of [['','Default'],['male','Male'],['female','Female']]) {
    el('option',label,avatar).value=value;
  }
  avatar.value=user.profile_avatar||'';
  const file=el('input','',el('label','Upload profile photo',editor));
  file.type='file';
  file.accept='image/jpeg,image/png,image/webp';
  el('small','Your photo will be compressed to under 300 KB.',editor);
  const remove=el('input','',el('label','Use demo picture instead of uploaded photo',editor));
  remove.type='checkbox';
  remove.closest('label').hidden=!currentPhoto;
  const customerType=el('select','',el('label','Customer type',editor));
  for(const [value,label] of [['retail','Retail'],['wholesale','Wholesale']])el('option',label,customerType).value=value;
  customerType.value=user.customer_type||'retail';
  const save=el('button','Save profile',editor);
  save.type='submit';
  btn('Cancel',()=>editor.remove(),editor);
  editor.onsubmit=event=>{
    event.preventDefault();
    if(save.disabled)return;
    save.disabled=true;
    run(async()=>{
      try {
        const details={name:name.value.trim(),phone:phone.value,profile_avatar:avatar.value,customer_type:customerType.value};
        if(file.files[0]) details.photo=await prepareProfilePhoto(file.files[0]);
        else if(remove.checked) details.photo='';
        user=await api('/auth/profile','PUT',details);
        $('message').textContent='Your profile was updated.';
        if(editor.isConnected)await profile();
      } finally {save.disabled=false;}
    });
  };
}

function profileCard(title, parent) {
  const card=el('section','',parent);
  card.className='profile-card';
  el('h3',title,card);
  return card;
}

function profileRow(parent, title, detail) {
  const row=el('article','',parent);
  el('strong',title,row);
  el('p',detail,row);
}

async function profile() {
  updateAccountGreeting();
  clear('My Account');
  const view=el('div','');
  view.className='profile-grid';
  const info=profileCard('Personal information',view);
  const avatar=el('span','',info);
  avatar.className='profile-avatar profile-avatar-large';
  showProfileAvatar(avatar,user.profile_avatar,'',user.name);
  displayDetails({name:user.name,email:user.email||'Not added','mobile number':user.phone||'Not added','customer type':user.customer_type==='wholesale'?(user.wholesale_approved?'Wholesale · Approved':'Wholesale · Awaiting approval'):'Retail'},info);
  let currentPhoto='';
  btn('Edit profile',()=>editProfile(info,currentPhoto),info);
  btn('Change password',changePassword,info);
  const loadPhoto=api('/auth/profile').then(data=>{
    currentPhoto=data.photo;
    if(info.isConnected)showProfileAvatar(avatar,user.profile_avatar,currentPhoto,user.name);
  }).catch(()=>{
    if(info.isConnected)el('small','Could not load your profile photo.',info);
  });

  const sections=[
    ['Saved addresses','/addresses','Manage addresses',addresses,'No saved addresses.',(a,c)=>profileRow(c,a.Recipient,[a.Line,a.City,a.PostalCode,a.Phone].filter(Boolean).join(', '))],
    ['Purchase history','/orders','View all orders',orders,'No orders yet.',orderSummary],
    ['My Wishlist','/wishlist','View all saved products',wishlist,'Your wishlist is empty.',(a,c)=>profileRow(c,a.Product.name,money(a.Product.price_paise))],
    ['Current cart','/cart','Open cart',cart,'Your cart is empty.',(a,c)=>profileRow(c,a.product.name,'Quantity '+a.quantity+' · '+money(a.subtotal_paise)+(a.available?'':' · Unavailable'))]
  ];
  await Promise.all([loadPhoto,...sections.map(async ([title,path,action,open,empty,render])=>{
    const card=profileCard(title,view);
    const content=el('div','',card);
    content.className='profile-items';
    btn(action,()=>open(),card);
    const status=el('p','Loading…',content);
    try {
      const data=await api(path);
      if(!view.isConnected)return;
      const rows=data.items??data;
      status.remove();
      if(!rows.length)el('p',empty,content);
      for(const row of rows.slice(0,3))render(row,content);
      if(rows.length>3)el('small','Showing the first 3 entries.',content);
    } catch {
      status.textContent='Could not load '+title.toLowerCase()+'.';
    }
  })]);
}

function changePassword() {
  clear('Change password',user.role==='customer'?'My Account':undefined);
  if(user.role==='customer')btn('Back to profile',profile);
  const editor=el('form','');
  editor.className='profile-editor';
  const current=el('input','',el('label','Current password',editor));
  Object.assign(current,{type:'password',autocomplete:'current-password',required:true,maxLength:72});
  const next=el('input','',el('label','New password',editor));
  Object.assign(next,{type:'password',autocomplete:'new-password',required:true});
  passwordChecklist(next);
  const submit=el('button','Change password',editor);
  submit.type='submit';
  editor.onsubmit=event=>{
    event.preventDefault();
    if(submit.disabled)return;
    submit.disabled=true;
    run(async()=>{
      try {
        await sessionTracker.clear();
        await api('/auth/password','PUT',{current_password:current.value,new_password:next.value});
        location.replace('/login?reason=password-changed');
      } finally {submit.disabled=false;}
    });
  };
}
