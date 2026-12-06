'use strict';

function inventoryMenu() {
  clear('Inventory');
  const menu = el('div', '');
  menu.className = 'inventory-menu';
  btn('View Inventory', () => recordList('Inventory', '/admin/inventory'), menu);
  btn('Add Product', addProductForm, menu);
}

function fieldLabel(key) {
  return key.replace(/([a-z])([A-Z])/g, '$1 $2').replace(/_/g, ' ')
    .replace(/\s*paise$/i, '').replace(/^./, c => c.toUpperCase());
}

function displayValue(key, value) {
  if (value == null || value === '' || String(value).startsWith('0001-01-01')) return '—';
  if (/paise$/i.test(key)) return money(value);
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  if (typeof value === 'string' && /^\d{4}-\d\d-\d\dT/.test(value))
    return new Date(value).toLocaleString('en-IN');
  return String(value).replace(key.toLowerCase()==='status' ? /_/g : /$^/, ' ');
}

function displayDetails(data, parent) {
  if (Array.isArray(data)) {
    if (!data.length) el('p', 'No records.', parent);
    for (const row of data) displayDetails(row, el('article', '', parent));
    return;
  }
  if (!data || typeof data !== 'object') { el('p', data ?? '—', parent); return; }
  const list = el('dl', '', parent);
  list.className = 'detail-list';
  for (const [key, value] of Object.entries(data)) {
    if (value && typeof value === 'object' && 'id' in value && !value.id) continue;
    el('dt', fieldLabel(key), list);
    const cell = el('dd', '', list);
    if (value && typeof value === 'object') displayDetails(value, cell);
    else cell.textContent = displayValue(key, value);
  }
}

const recordFields = {
  Inventory: ['name','sku','category','price_paise','quantity','status','expiry_date'],
  Customers: ['name','email','phone','customer_type','wholesale_approved','active','created_at'],
  Payments: ['id','OrderID','Method','AmountPaise','Status','Reference','updated_at'],
  'Admin orders': ['id','customer_name','Fulfillment','Status','TotalPaise','DeliveryAddress','created_at'],
  Sales: ['day','orders','gross_paise'],
  'Order margins': ['order_id','merchandise_paise','cost_paise','margin_paise'],
  'Admin returns': ['id','OrderItemID','Reason','Status','AdminNote','created_at'],
  'Admin refunds': ['id','ReturnRequestID','AmountPaise','Status','Reference'],
  'Admin reviews': ['id','UserID','ProductID','Rating','Comment','hidden'],
  'Delivery areas': ['PostalCode','ChargePaise','MinOrderPaise','FreeDeliveryAbovePaise','Active'],
  Coupons: ['Code','DiscountPercent','ExpiresAt','Active']
};
function customerDetails(customer, details, back) {
  const avatar=el('span','',details);
  avatar.className='profile-avatar profile-avatar-large';
  showProfileAvatar(avatar,customer.profile_avatar,'',customer.name);
  const {profile_avatar,email,...fields}=customer;
  displayDetails({'login email':email,...fields},details);
  const actions=el('div','',details);
  actions.className='customer-actions';
  async function update(field,value) {
    Object.assign(customer,await api('/admin/customers/'+customer.id,'PUT',{[field]:value}));
    details.querySelectorAll(':scope > :not(summary)').forEach(node=>node.remove());
    customerDetails(customer,details,back);
    details.open=false;
    details.open=true;
    const row=details.closest('tr');
    if(row) {
      row.cells[3].textContent=displayValue('customer_type',customer.customer_type);
      row.cells[4].textContent=displayValue('wholesale_approved',customer.wholesale_approved);
      row.cells[5].textContent=displayValue('active',customer.active);
    }
  }
  btn(customer.active?'Block customer':'Unblock customer',()=>update('active',!customer.active),actions);
  if(customer.customer_type==='wholesale') {
    btn(customer.wholesale_approved?'Revoke wholesale':'Approve wholesale',()=>update('wholesale_approved',!customer.wholesale_approved),actions);
  }
  btn('View orders',()=>recordList('Admin orders','/admin/orders',1,'',{...customer,back}),details);
  let loading=false;
  let loaded=false;
  details.ontoggle=async () => {
    if (!details.open || loading || loaded) return;
    loading=true;
    try {
      const {photo}=await api('/admin/customers/'+customer.id+'/photo');
      if (details.isConnected) showProfileAvatar(avatar,customer.profile_avatar,photo,customer.name);
      loaded=true;
    } catch {
      avatar.title='Could not load the uploaded photo. Reopen to retry.';
    } finally { loading=false; }
  };
}

function adminOrderDetails(row,details,refresh) {
  const content=el('div','',details);
  let loading=false;
  let loaded=false;
  details.ontoggle=async()=>{
    if(!details.open || loading || loaded)return;
    loading=true;
    content.replaceChildren();
    try {
      const {order,payment,history}=await api('/admin/orders/'+row.id);
      if(!details.isConnected)return;
      displayDetails({order,payment,history},content);
      const actions=el('div','',content);
      actions.className='customer-actions';
      const route='/admin/orders/'+row.id;
      const status=(label,next)=>btn(label,async()=>{
        if(next==='cancelled'&&!confirm('Cancel this order and return its items to stock?'))return;
        await api(route+'/status','PUT',{status:next});
        await refresh();
      },actions);
      if(order.Status==='pending'&&payment.Method==='cod'&&payment.Status==='pending')
        status('Accept order','confirmed');
      if(['pending','confirmed'].includes(order.Status)&&payment.Status==='pending')
        status('Reject / cancel','cancelled');
      if(order.Status==='confirmed')status(order.Fulfillment==='pickup'?'Ready for pickup':'Mark packed','packed');
      if(order.Status==='packed'&&order.Fulfillment!=='pickup')status('Mark dispatched','shipped');
      if(order.Status==='shipped'||(order.Status==='packed'&&order.Fulfillment==='pickup')){
        const label=order.Fulfillment==='pickup'?'Mark collected':'Mark delivered';
        status(label+(payment.Method==='cod'?' and cash received':''),'delivered');
      }
      if(order.Status==='pending' && payment.Method==='upi' && payment.Status==='submitted') {
        const verification=el('form','',actions);
        const decision=el('select','',el('label','UPI decision ',verification));
        el('option','Approve',decision).value='approve';
        el('option','Reject',decision).value='reject';
        const note=el('input','',el('label','Verification note ',verification));
        note.required=true;note.maxLength=200;
        el('button','Save decision',verification).type='submit';
        verification.onsubmit=event=>{
          event.preventDefault();
          run(async()=>{
            await api(route+'/payment/verify','POST',{decision:decision.value,note:note.value.trim()});
            await refresh();
          });
        };
      }
      loaded=true;
    } catch(error){el('p',error.message,content);}
    finally{loading=false;}
  };
}

function confirmInventoryDelete(name) {
  const dialog=$('inventory-delete-dialog');
  $('inventory-delete-description').textContent='Remove '+name+' from the storefront and inventory list?';
  dialog.returnValue='cancel';
  return new Promise(resolve=>{
    dialog.addEventListener('close',()=>resolve(dialog.returnValue==='delete'),{once:true});
    dialog.showModal();
  });
}

function inventoryStockDot(row, parent) {
  const level=row.quantity<=5?'low':row.quantity<=10?'medium':'high';
  const cell=el('td','',parent);
  cell.className='inventory-stock-cell';
  const dot=el('span','',cell);
  dot.className='inventory-stock-dot '+level;
  dot.setAttribute('role','img');
  dot.setAttribute('aria-label',row.quantity+' in stock');
  dot.title=row.quantity+' in stock';
}

function inventoryActions(row, cell, reload) {
  const actions=el('div','',cell);
  actions.className='inventory-row-actions';
  const details=el('div','',cell);
  details.hidden=true;
  displayDetails(row,details);
  function action(symbol, title, fn) {
    const control=btn(symbol,fn,actions);
    control.className='inventory-row-icon';
    control.setAttribute('aria-label',title+' '+row.name);
    control.title=title;
    return control;
  }
  const view=action('👁','View',()=>{
    details.hidden=!details.hidden;
    view.setAttribute('aria-expanded',String(!details.hidden));
  });
  view.setAttribute('aria-expanded','false');
  action('✎','Edit',()=>productForm(row,reload));
  if(row.active===false) {
    action('↻','Restore',async()=>{await api('/admin/products/'+row.product_id+'/activate','POST');await reload();});
    return;
  }
  action('🗑︎','Delete',async()=>{
    if(!await confirmInventoryDelete(row.name))return;
    await api('/admin/products/'+row.product_id,'DELETE');
    $('message').textContent=row.name+' removed.';
    await reload();
  }).classList.add('danger');
}

const dashboardMetrics = [
  ["completed_refunds_paise","Completed refunds","Admin refunds","/admin/refunds?status=completed"],
  ["customers","Customers","Customers","/admin/customers"],
  ["expired_products","Expired products","Inventory","/admin/inventory?expiry=expired"],
  ["expiring_within_30_days","Expiring within 30 days","Inventory","/admin/inventory?expiry=soon"],
  ["gross_margin_costed_orders_paise","Gross margin on costed orders","Order margins","/admin/reports/margins"],
  ["gross_paid_paise","Gross paid","Payments","/admin/payments?status=paid"],
  ["low_stock","Low stock","Inventory","/admin/inventory?status=low_stock"],
  ["net_receipts_paise","Net receipts"],
  ["orders","Orders","Admin orders","/admin/orders"],
  ["orders_today","Orders today","Admin orders","/admin/orders?today=true"],
  ["out_of_stock","Out of stock","Inventory","/admin/inventory?status=out_of_stock"],
  ["pending_orders","Pending orders","Admin orders","/admin/orders?status=pending"],
  ["pending_payments","Pending payments","Payments","/admin/payments?status=open"],
  ["pending_refunds","Pending refunds","Admin refunds","/admin/refunds?status=pending"],
  ["pending_returns","Pending returns","Admin returns","/admin/returns?status=pending"]
];


function stepBack(back, section) {
  const heading=panel.querySelector('h2');
  const header=el('div','');
  header.className='account-step-heading';
  panel.prepend(header);
  const button=btn('←',back,header);
  button.className='account-step-back';
  button.title='Back to '+section;
  button.setAttribute('aria-label',button.title);
  header.append(heading);
}

function renderDashboardCards(grid, metrics) {
  const open=(label,title,path,back=dashboardView)=>recordList(title,path,1,'',null,null,false,{
    label,back,backLabel:back===netReceipts?'Net receipts':'Dashboard'
  });
  for(const [key,label,title,path] of dashboardMetrics) {
    const action=path ? ()=>open(label,title,path) : netReceipts;
    const card=btn('',action,grid);
    card.className='dashboard-metric';
    el('span',label,card);
    el('strong',displayValue(key,metrics[key]),card);
  }

  function netReceipts() {
    clear('Net receipts','Dashboard');
    stepBack(dashboardView,'Dashboard');
    displayDetails({gross_paid_paise:metrics.gross_paid_paise,completed_refunds_paise:metrics.completed_refunds_paise,net_receipts_paise:metrics.net_receipts_paise},panel);
    btn('View paid payments',()=>open('Gross paid','Payments','/admin/payments?status=paid',netReceipts));
    btn('View completed refunds',()=>open('Completed refunds','Admin refunds','/admin/refunds?status=completed',netReceipts));
  }
}

async function recordList(title,path,page=1,search='',customer=null,openCustomerId=null,inactive=false,drill=null) {
  clear(drill ? drill.label : customer ? 'Orders for '+customer.name : title,drill ? 'Dashboard' : customer ? 'Customers' : null);
  const view = el('div','');
  const [endpoint,query] = path.split('?');
  const params = new URLSearchParams(query);
  params.set('page_size','10');
  params.set('page',String(page));
  if(customer) params.set('user_id',customer.id);
  if(drill || customer) stepBack(drill ? drill.back : customer.back,drill ? drill.backLabel : 'Customers');
  const reload=(nextPage=page,nextSearch=search,nextInactive=inactive)=>recordList(title,path,nextPage,nextSearch,customer,null,nextInactive,drill);
  if(title==='Inventory') {
    params.set(inactive?'inactive_only':'active_only','true');
    if(!drill) {
      btn(inactive?'Show active products':'Show inactive products',()=>reload(1,search,!inactive),view);
      btn('Add Product',addProductForm,view);
    }
    const filters=el('form','',view);
    filters.setAttribute('role','search');
    const label=el('label','Search by product name ',filters);
    const input=el('input','',label);
    input.type='search';
    input.maxLength=200;
    input.value=search;
    input.placeholder='Enter product name';
    el('button','Search',filters).type='submit';
    if(search) {
      params.set('search',search);
      btn('Clear search',()=>reload(1,''),filters);
    }
    filters.onsubmit=event=>{
      event.preventDefault();
      run(()=>reload(1,input.value.trim()));
    };
  }
  const local = title==='Sales';
  const data = await api(local ? path : endpoint+'?'+params);
  if(!view.isConnected) return;
  let rows = Array.isArray(data) ? data : data.items;
  if(local) rows=rows.slice().reverse().slice((page-1)*10);
  if(title==='Inventory' && !rows.length && page>1) return reload(page-1);
  const hasNext = data.total !== undefined ? page*10<data.total : rows.length>10;
  rows=rows.slice(0,10).map(row=>row.review ? {...row.review,hidden:row.hidden} : row);
  if(!rows.length) el('p',customer ? 'No orders for this customer.' : search ? 'No products match your search.' : 'No records to show.',view);
  else {
    const wrap=el('div','',view); wrap.className='record-table';
    const table=el('table','',wrap);
    const head=el('tr','',el('thead','',table));
    const columns=recordFields[title] || Object.keys(rows[0]).filter(k=>typeof rows[0][k]!=='object');
    if(title==='Inventory') {
      const stock=el('th','',head);
      stock.scope='col';
      stock.className='inventory-stock-heading';
      stock.setAttribute('aria-label','Stock level');
    }
    for(const key of columns) el('th',title==='Customers' && key==='email'?'Login email':fieldLabel(key),head).scope='col';
    el('th',title==='Inventory'?'Actions':'Details',head).scope='col';
    const body=el('tbody','',table);
    for(const row of rows) {
      const tr=el('tr','',body);
      if(title==='Inventory') inventoryStockDot(row,tr);
      for(const key of columns) el('td',displayValue(key,row[key]),tr);
      const cell=el('td','',tr);
      if(title==='Inventory') {
        inventoryActions(row,cell,()=>reload());
        continue;
      }
      const details=el('details','',cell);
      el('summary','View',details);
      if (title==='Customers') {
        customerDetails(row,details,()=>recordList(title,path,page,search,null,row.id,false,drill));
        if (row.id===openCustomerId) {
          details.open=true;
          details.querySelector('summary').focus();
        }
      } else if(title==='Admin orders') {
        adminOrderDetails(row,details,()=>reload());
      } else displayDetails(row,details);
    }
  }
  const nav=el('div','',view);nav.className='page-controls';
  btn('Previous',()=>reload(page-1),nav).disabled=page===1;
  el('span','Page '+page+(data.total!==undefined?' of '+Math.max(1,Math.ceil(data.total/10)):''),nav);
  btn('Next',()=>reload(page+1),nav).disabled=!hasNext;
}

async function readPhoto(file) {
  if(!file) return '';
  const bitmap=await createImageBitmap(file);
  try {
    const scale=Math.min(1,900/Math.max(bitmap.width,bitmap.height));
    const canvas=document.createElement('canvas');
    canvas.width=Math.max(1,Math.round(bitmap.width*scale));
    canvas.height=Math.max(1,Math.round(bitmap.height*scale));
    const ctx=canvas.getContext('2d');
    ctx.fillStyle='white';ctx.fillRect(0,0,canvas.width,canvas.height);
    ctx.drawImage(bitmap,0,0,canvas.width,canvas.height);
    const image=canvas.toDataURL('image/jpeg',0.78);
    if(image.length>750000) throw Error('Please select a smaller image.');
    return image;
  } finally { bitmap.close(); }
}

function addProductForm() {
  return productForm(null,()=>recordList('Inventory','/admin/inventory'));
}

async function productForm(product, back) {
  clear(product?'Edit Product':'Add Product','Inventory');
  const f=el('form','');f.className='product-editor';
  function field(label,name,type,attrs={}) {
    const wrapper=el('label',label,f);
    const input=el(type==='select'||type==='textarea'?type:'input','',wrapper);
    if(input.tagName==='INPUT') input.type=type;
    input.name=name; Object.assign(input,attrs);return input;
  }
  const name=field('Product name','name','text',{required:true,maxLength:200});
  const category=field('Category','category','select',{required:true});
  const first=el('option','Select category',category);first.value='';
  const sku=field('SKU','sku','text',{required:true,maxLength:80});
  const price=field('Selling price (₹)','price','number',{required:true,min:'0',max:'10000000',step:'0.01'});
  const brand=field('Brand','brand','text',{maxLength:100});
  const barcode=field('Barcode','barcode','text',{maxLength:80});
  const expiry=field('Expiry date','expiry','date');
  const mrp=field('MRP (₹)','mrp','number',{min:'0',step:'0.01'});
  const cost=field('Purchase price (₹)','cost','number',{min:'0',step:'0.01'});
  const wholesale=field('Wholesale price (₹)','wholesale','number',{min:'0',step:'0.01'});
  const minimum=field('Minimum wholesale quantity','minimum','number',{min:'0',max:'1000',step:'1'});
  const quantity=product?null:field('Opening quantity','quantity','number',{required:true,min:'0',max:'1000000000',step:'1',value:'0'});
  const photo=field(product?'Replace product image (optional)':'Product image','photo','file',{accept:'image/jpeg,image/png,image/webp'});
  const description=field('Description','description','textarea',{maxLength:10000,rows:3});
  const submit=el('button','Save product',f);submit.type='submit';submit.disabled=true;
  btn(product?'Cancel':'View Inventory',back,f);
  for(const c of await api('/categories')) el('option',c.name,category).value=c.id;
  if(product) {
    name.value=product.name;
    sku.value=product.sku;
    price.value=(product.price_paise/100).toFixed(2);
    category.value=product.category_id;
    description.value=product.description;
    brand.value=product.brand||'';
    barcode.value=product.barcode||'';
    expiry.value=product.expiry_date||'';
    mrp.value=product.mrp_paise?product.mrp_paise/100:'';
    cost.value=product.purchase_price_paise?product.purchase_price_paise/100:'';
    wholesale.value=product.wholesale_price_paise?product.wholesale_price_paise/100:'';
    minimum.value=product.wholesale_min_quantity||'';
  }
  submit.disabled=false;
  f.onsubmit=e=>{e.preventDefault();if(submit.disabled)return;submit.disabled=true;run(async()=>{
    try {
      const payload={name:name.value.trim(),sku:sku.value.trim(),
        category_id:Number(category.value),price_paise:Math.round(Number(price.value)*100),
        description:description.value.trim(),image:await readPhoto(photo.files[0]),
        brand:brand.value.trim(),barcode:barcode.value.trim(),expiry_date:expiry.value,
        mrp_paise:Math.round(Number(mrp.value)*100),purchase_price_paise:Math.round(Number(cost.value)*100),
        wholesale_price_paise:Math.round(Number(wholesale.value)*100),wholesale_min_quantity:Number(minimum.value)};
      if(quantity)payload.quantity=Number(quantity.value);
      await api(product?'/admin/products/'+product.product_id:'/admin/products',product?'PUT':'POST',payload);
      $('message').textContent=name.value+(product?' updated.':' added to inventory.');
      await back();
    } finally { submit.disabled=false; }
  });};
}
