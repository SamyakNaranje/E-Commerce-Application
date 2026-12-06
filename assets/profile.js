'use strict';

function orderSummary(order, parent) {
  const row = el('article', '', parent);
  el('strong', 'Order #'+order.id+' · '+money(order.TotalPaise), row);
  el('p', new Date(order.created_at).toLocaleDateString('en-IN')+' · '+order.Status.replaceAll('_',' '), row);
  if (order.Items?.length) {
    const list=el('ul','',row);
    for (const item of order.Items) el('li',item.ProductName+' × '+item.Quantity,list);
  }
  return row;
}

function editProfile(card) {
  if(card.querySelector('form')) return;
  const editor=el('form','',card);
  editor.className='profile-editor';
  const name=el('input','',el('label','Full name',editor));
  Object.assign(name,{required:true,maxLength:120,autocomplete:'name',value:user.name});
  const phone=el('input','',el('label','Mobile number',editor));
  Object.assign(phone,{type:'tel',pattern:'[6-9][0-9]{9}',autocomplete:'tel-national',placeholder:'10-digit mobile number',value:user.phone||''});
  const save=el('button','Save profile',editor);
  save.type='submit';
  btn('Cancel',()=>editor.remove(),editor);
  editor.onsubmit=event=>{
    event.preventDefault();
    if(save.disabled)return;
    save.disabled=true;
    run(async()=>{
      try {
        user=await api('/auth/profile','PUT',{name:name.value.trim(),phone:phone.value.trim()});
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
  clear('My Account');
  const view=el('div','');
  view.className='profile-grid';
  const info=profileCard('Personal information',view);
  displayDetails({name:user.name,email:user.email,'mobile number':user.phone||'Not added'},info);
  btn('Edit profile',()=>editProfile(info),info);

  const sections=[
    ['Saved addresses','/addresses','Manage addresses',addresses,'No saved addresses.',(a,c)=>profileRow(c,a.Recipient,[a.Line,a.City,a.PostalCode,a.Phone].filter(Boolean).join(', '))],
    ['Purchase history','/orders','View all orders',orders,'No orders yet.',orderSummary],
    ['My Wishlist','/wishlist','View all saved products',wishlist,'Your wishlist is empty.',(a,c)=>profileRow(c,a.Product.name,money(a.Product.price_paise))],
    ['Current cart','/cart','Open cart',cart,'Your cart is empty.',(a,c)=>profileRow(c,a.product.name,'Quantity '+a.quantity+' · '+money(a.subtotal_paise)+(a.available?'':' · Unavailable'))]
  ];
  await Promise.all(sections.map(async ([title,path,action,open,empty,render])=>{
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
  }));
}
