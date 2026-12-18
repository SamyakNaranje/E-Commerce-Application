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
  if (['status','fromstatus','tostatus'].includes(key.toLowerCase()) && value==='shipped') return 'Dispatched';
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
  Payments: ['id','OrderID','Method','gateway','AmountPaise','Status','order_status','refund_status','razorpay_payment_id','Reference','updated_at'],
  'Admin orders': ['id','customer_name','Fulfillment','Status','payment_status','TotalPaise','DeliveryAddress','created_at'],
  Sales: ['day','orders','gross_paise'],
  'Order margins': ['order_id','merchandise_paise','cost_paise','margin_paise'],
  'Admin refunds': ['id','ReturnRequestID','AmountPaise','Status','Reference'],
  'Admin reviews': ['id','UserID','ProductID','Rating','Comment','hidden'],
  'Delivery areas': ['PostalCode','ChargePaise','MinOrderPaise','FreeDeliveryAbovePaise','Active'],
  Coupons: ['Code','DiscountPaise','DiscountPercent','MinimumSubtotalPaise','ExpiresAt','Active']
};
function customerDetails(customer, details, back, row) {
  let photo='';
  let loaded=false;
  let loading=false;
  let avatar;

  function render() {
    details.replaceChildren();
    avatar=el('span','',details);
    avatar.className='profile-avatar profile-avatar-large';
    showProfileAvatar(avatar,customer.profile_avatar,photo,customer.name);
    const {profile_avatar,email,...fields}=customer;
    displayDetails({'login email':email,...fields},details);
    const actions=el('div','',details);
    actions.className='customer-actions';
    async function update(field,value) {
      Object.assign(customer,await api('/admin/customers/'+customer.id,'PUT',{[field]:value}));
      row.cells[3].textContent=displayValue('customer_type',customer.customer_type);
      row.cells[4].textContent=displayValue('wholesale_approved',customer.wholesale_approved);
      row.cells[5].textContent=displayValue('active',customer.active);
      render();
    }
    btn(customer.active?'Block customer':'Unblock customer',()=>update('active',!customer.active),actions);
    if(customer.customer_type==='wholesale') {
      btn(customer.wholesale_approved?'Revoke wholesale':'Approve wholesale',()=>update('wholesale_approved',!customer.wholesale_approved),actions);
    }
    btn('View orders',()=>recordList('Admin orders','/admin/orders',1,'',{...customer,back}),details);
  }

  render();
  return async ()=>{
    if(loading || loaded) return;
    loading=true;
    try {
      ({photo}=await api('/admin/customers/'+customer.id+'/photo'));
      if(details.isConnected) showProfileAvatar(avatar,customer.profile_avatar,photo,customer.name);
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
  return async()=>{
    if(loading || loaded)return;
    loading=true;
    content.replaceChildren();
    try {
      const {order,payment,history,customer_contact}=await api('/admin/orders/'+row.id);
      if(!details.isConnected)return;
      const {Items,...orderFields}=order;
      const paymentDetails=payment.gateway==='razorpay'?{
        gateway:'Razorpay',method:payment.Method.toUpperCase(),status:payment.Status,amount_paise:payment.AmountPaise,currency:'INR',
        refund_status:payment.refund_status,refund_id:payment.razorpay_refund_id,
        razorpay_order_id:payment.razorpay_order_id,razorpay_payment_id:payment.razorpay_payment_id,
        bank_reference:payment.Reference?.startsWith('RAZORPAY-')?'':payment.Reference,
        verified_at:payment.upi_transaction?.verified_at,verification_source:payment.upi_transaction?.verification_source,
      }:payment;
      const sections=[[['awaiting_payment','payment_expired'].includes(order.Status)?'Checkout reservation':'Order',orderFields]];
      if(customer_contact)sections.push(['Customer and delivery details',customer_contact]);
      sections.push(['Order items',Items || []],['Payment',paymentDetails],['Order history',history]);
      for(const [heading,records] of sections) {
        const section=el('section','',content);
        el('h4',heading,section);
        displayDetails(records,section);
      }
      const actions=el('div','',content);
      actions.className='customer-actions';
      const route='/admin/orders/'+row.id;
      const status=(label,next)=>btn(label,async()=>{
        if(next==='cancelled'&&!confirm('Cancel this order and return its items to stock?'))return;
        await api(route+'/status','PUT',{status:next});
        await refresh();
      },actions);
      if(order.Status==='pending'&&(payment.Status==='paid'||(payment.Method==='cod'&&payment.Status==='pending')))
        status('Confirm order','confirmed');
      if(['pending','confirmed','awaiting_payment'].includes(order.Status)&&payment.Status==='pending')
        status('Reject / cancel','cancelled');
      if(order.Status==='confirmed')status(order.Fulfillment==='pickup'?'Ready for pickup':'Mark packed','packed');
      if(order.Fulfillment==='pickup'&&order.Status==='packed')
        status('Mark collected'+(payment.Method==='cod'?' and cash received':''),'delivered');
      if(order.Fulfillment==='delivery'&&(order.Status==='packed'||(order.Status==='shipped'&&!order.delivery_executive_id))) {
        await deliveryAssignment(order,route,actions,refresh);
      }
      if(order.Fulfillment==='delivery'&&order.Status==='delivered'&&payment.Method==='cod'&&payment.AmountPaise>0&&['paid','pending'].includes(payment.Status)) {
        const next=payment.Status==='paid'?'pending':'paid';
        const label=next==='pending'?'Reopen cash payment':'Confirm cash payment';
        btn(label,async()=>{
          const question=next==='pending'?'Change this cash payment to Pending? Only an admin can confirm it again.':'Confirm that the cash has been received?';
          if(!confirm(question))return;
          await api(route+'/cash-payment','PUT',{status:next});
          await refresh();
        },actions);
      }
      if(['pending','awaiting_payment'].includes(order.Status) && payment.Method==='upi' && payment.gateway!=='razorpay' && ['pending','submitted'].includes(payment.Status)) {
        const verification=el('form','',actions);
        const decision=el('select','',el('label','UPI payment action ',verification));
        el('option','Select an action',decision).value='';
        decision.required=true;
        el('option','Confirm UPI payment',decision).value='approve';
        const submitted=payment.Status==='submitted';
        if(submitted) el('option','Reject submitted reference',decision).value='reject';
        el('p','Match the '+money(payment.AmountPaise)+' credit and UPI reference in your bank or merchant app before confirming.',verification);
        const reference=el('input','',el('label','Bank UPI reference / UTR ',verification));
        reference.maxLength=100;
        reference.minLength=6;
        if(submitted) {
          reference.value=payment.Reference;
          reference.readOnly=true;
        }
        const note=el('input','',el('label','Verification note ',verification));
        note.required=true;note.maxLength=200;
        const payerFields = {};
        for(const [key,label,max] of [['payer_name','Payer name',120],['payer_upi_id','Payer UPI ID',160],['bank_name','Bank name',120],['upi_app','UPI app',80]]) {
          const field = el('input','',el('label',label,verification));
          field.maxLength = max;
          payerFields[key] = field;
        }
        function selectDecision() {
          reference.disabled=decision.value!=='approve';
          reference.required=!submitted && !reference.disabled;
          reference.closest('label').hidden=reference.disabled;
          for(const field of Object.values(payerFields)) {
            field.disabled = decision.value!=='approve';
            field.closest('label').hidden = field.disabled;
          }
        }
        decision.onchange = selectDecision;
        selectDecision();
        el('button','Save decision',verification).type='submit';
        verification.onsubmit=event=>{
          event.preventDefault();
          run(async()=>{
            const payer=Object.fromEntries(Object.entries(payerFields).filter(([,field])=>!field.disabled).map(([key,field])=>[key,field.value.trim()]));
            await api(route+'/payment/verify','POST',{decision:decision.value,note:note.value.trim(),reference:reference.disabled?'':reference.value.trim(),...payer});
            await refresh();
          });
        };
      }
      loaded=true;
    } catch(error){el('p',error.message,content);}
    finally{loading=false;}
  };
}

async function deliveryAssignment(order, route, parent, refresh) {
  const section=el('div','',parent);
  try {
    const staff=await api('/admin/delivery-executives');
    if(!section.isConnected)return;
    if(!staff.length){
      el('p','Create a delivery executive account before assigning orders.',section);
      btn('Manage delivery executives',deliveryExecutiveAdmin,section);
      return;
    }
    const form=el('form','',section);
    const executive=el('select','',el('label','Delivery executive',form));
    el('option','Select an executive',executive).value='';
    for(const person of staff) el('option',person.name,executive).value=person.id;
    executive.required=true;
    executive.value=order.delivery_executive_id||'';
    const save=el('button',order.delivery_executive_id?'Update assignment':'Assign order',form);
    save.type='submit';
    form.onsubmit=event=>{
      event.preventDefault();
      run(async()=>{
        save.disabled=true;
        try {
          await api(route+'/delivery-executive','PUT',{executive_id:Number(executive.value)});
          await refresh();
          $('message').textContent='Delivery executive assigned.';
        } finally { save.disabled=false; }
      });
    };
  } catch(error) {
    el('p',error.message,section);
  }
}

async function deliveryExecutiveAdmin() {
  clear('Delivery executives','Delivery executives');
  const view=el('div','');
  el('h3','Available delivery executives',view);
  const staff=await api('/admin/delivery-executives');
  if(!view.isConnected)return;
  if(!staff.length) {
    el('p','No delivery executives yet.',view);
  } else {
    const wrap=el('div','',view);
    wrap.className='record-table';
    const table=el('table','',wrap);
    const head=el('tr','',el('thead','',table));
    for(const label of ['Full name','Username','Actions']) el('th',label,head).scope='col';
    const body=el('tbody','',table);
    staff.forEach((person,index)=>{
      const row=el('tr','',body);
      if(index%2===0) row.className='record-row-odd';
      el('td',person.name,row);
      el('td',person.username||'—',row);
      const remove=btn('Delete',async()=>{
        if(!confirm('Delete the delivery executive account for '+person.name+' ('+(person.username||person.id)+')? They will lose access.'))return;
        remove.disabled=true;
        try {
          await api('/admin/delivery-executives/'+person.id,'DELETE');
          if(view.isConnected){
            await deliveryExecutiveAdmin();
            $('message').textContent='Delivery executive account deleted.';
          }
        } catch(error) {
          if(!view.isConnected)return;
          const message=$('message');
          message.textContent=error.message;
          message.scrollIntoView({block:'nearest'});
        } finally { remove.disabled=false; }
      },el('td','',row));
    });
  }
  const open=btn('Create new account',()=>{
    create.hidden=false;
    open.setAttribute('aria-expanded','true');
    create.elements.name.focus();
  },view);
  open.setAttribute('aria-expanded','false');
  open.setAttribute('aria-controls','delivery-executive-create');
  const create=form([['name','text'],['username','text'],['email','email'],['password','password']],async values=>{
    save.disabled=true;
    try {
      await api('/admin/delivery-executives','POST',values);
      await deliveryExecutiveAdmin();
      $('message').textContent='Delivery executive account created.';
    } finally {
      save.disabled=false;
    }
  },view);
  create.id='delivery-executive-create';
  create.hidden=true;
  create.elements.name.placeholder='Full name';
  create.elements.name.setAttribute('aria-label','Full name');
  create.elements.username.placeholder='Username';
  create.elements.username.maxLength=32;
  create.elements.username.setAttribute('aria-label','Username');
  create.elements.email.required=false;
  create.elements.email.placeholder='Email (optional)';
  create.elements.email.setAttribute('aria-label','Login email');
  create.elements.password.placeholder='Password';
  create.elements.password.setAttribute('aria-label','Initial password');
  Object.assign(create.elements.password,{autocomplete:'new-password'});
  const save=create.querySelector('button[type=submit]')||create.querySelector('button');
  passwordChecklist(create.elements.password);
  save.textContent='Create delivery account';
  btn('Cancel',()=>{
    create.reset();
    create.hidden=true;
    open.setAttribute('aria-expanded','false');
    open.focus();
  },create);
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
  function action(symbol, title, fn) {
    const control=btn(symbol,fn,actions);
    control.className='inventory-row-icon';
    control.setAttribute('aria-label',title+' '+row.name);
    control.title=title;
    return control;
  }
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
  ["orders_to_confirm","Orders to be confirmed","Admin orders","/admin/orders?queue=confirm"],
  ["orders_to_pack","Orders to be packed for delivery","Admin orders","/admin/orders?queue=pack_delivery"],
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
  ["pending_refunds","Pending refunds","Admin refunds","/admin/refunds?status=pending"]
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

async function confirmedDeliveryOrders() {
  const delivery=[];
  for(let page=1;;page++){
    const data=await api('/admin/orders?status=confirmed&page_size=10&page='+page);
    const rows=data.items.slice(0,10);
    delivery.push(...rows.filter(order=>order.Fulfillment==='delivery'));
    if(!rows.length || page*10>=data.total)return delivery;
  }
}

async function fillOrderQueueCounts(metrics) {
  if(!Number.isFinite(metrics.orders_to_confirm)){
    metrics.orders_to_confirm=metrics.pending_orders;
  }
  if(!Number.isFinite(metrics.orders_to_pack)){
    metrics.orders_to_pack=(await confirmedDeliveryOrders()).length;
  }
  return metrics;
}

function renderDashboardCards(grid, metrics, legacyQueues) {
  const open=(label,title,path,back=dashboardView,legacyPacking=false)=>recordList(title,path,1,'',null,null,false,{
    label,back,legacyPacking,backLabel:back===netReceipts?'Net receipts':'Dashboard'
  });
  for(const [key,label,title,path] of dashboardMetrics) {
    const legacyPacking=legacyQueues && key==='orders_to_pack';
    const target=legacyQueues && key==='orders_to_confirm'?'/admin/orders?status=pending':path;
    const action=target ? ()=>open(label,title,target,dashboardView,legacyPacking) : netReceipts;
    const card=btn('',action,grid);
    card.className='dashboard-metric';
    el('span',label,card);
    const count=el('strong',displayValue(key,metrics[key]),card);
    count.dataset.metric=key;
  }

  function netReceipts() {
    clear('Net receipts','Dashboard');
    stepBack(dashboardView,'Dashboard');
    displayDetails({gross_paid_paise:metrics.gross_paid_paise,completed_refunds_paise:metrics.completed_refunds_paise,net_receipts_paise:metrics.net_receipts_paise},panel);
    btn('View paid payments',()=>open('Gross paid','Payments','/admin/payments?status=paid',netReceipts));
    btn('View completed refunds',()=>open('Completed refunds','Admin refunds','/admin/refunds?status=completed',netReceipts));
  }
}

function couponExpiryPicker(input) {
  const istMillis=330*60*1000;
  const isoDay=date=>date.toISOString().slice(0,10);
  const monthFormat=new Intl.DateTimeFormat('en-IN',{month:'long',year:'numeric',timeZone:'UTC'});
  const dateFormat=new Intl.DateTimeFormat('en-IN',{dateStyle:'medium',timeStyle:'short',timeZone:'Asia/Kolkata'});
  const trigger=btn('Select date and time (IST)',open,input.parentElement);
  trigger.className='coupon-expiry-trigger';
  const dialog=el('dialog','',input.form.parentElement);
  dialog.className='coupon-expiry-dialog';
  dialog.setAttribute('aria-labelledby','coupon-expiry-title');
  trigger.setAttribute('aria-haspopup','dialog');
  const title=el('h3','Coupon expiry (IST)',dialog);
  title.id='coupon-expiry-title';
  const layout=el('div','',dialog);
  layout.className='coupon-expiry-layout';
  const calendar=el('div','',layout);
  const monthBar=el('div','',calendar);
  monthBar.className='coupon-month-bar';
  const previous=btn('‹',()=>moveMonth(-1),monthBar);
  previous.setAttribute('aria-label','Previous month');
  const monthLabel=el('strong','',monthBar);
  monthLabel.setAttribute('aria-live','polite');
  btn('›',()=>moveMonth(1),monthBar).setAttribute('aria-label','Next month');
  const weekdays=el('div','',calendar);
  weekdays.className='coupon-calendar-grid coupon-weekdays';
  for(const day of ['Mo','Tu','We','Th','Fr','Sa','Su'])el('span',day,weekdays);
  const days=el('div','',calendar);
  days.className='coupon-calendar-grid';
  const times=el('div','',layout);
  times.className='coupon-time-panel';
  el('strong','Time (IST)',times);
  const time=el('input','',el('label','Custom time',times));
  time.type='time';
  const slots=el('div','',times);
  slots.className='coupon-time-slots';
  const footer=el('div','',dialog);
  footer.className='coupon-expiry-actions';
  btn('Today',()=>{
    selected=isoDay(new Date(Date.now()+istMillis));
    month=new Date(selected+'T00:00:00Z');
    render();
  },footer);
  const message=el('p','',dialog);
  message.setAttribute('role','status');
  btn('Cancel',()=>dialog.close(),footer).className='coupon-expiry-cancel';
  const apply=btn('Apply',()=>{
    const expiry=Date.parse(selected+'T'+time.value+':00+05:30');
    if(!Number.isFinite(expiry) || expiry<=Date.now()){
      message.textContent='Choose a date and time in the future.';
      return;
    }
    input.value=new Date(expiry).toISOString();
    trigger.textContent=dateFormat.format(expiry)+' IST';
    dialog.close();
  },footer);
  time.addEventListener('input',renderTimes);
  let selected,month,today;

  function open(){
    today=isoDay(new Date(Date.now()+istMillis));
    const upcoming=new Date(Math.ceil((Date.now()+istMillis+60000)/1800000)*1800000);
    const value=input.value?new Date(Date.parse(input.value)+istMillis):upcoming;
    selected=isoDay(value);
    month=new Date(selected+'T00:00:00Z');
    time.value=value.toISOString().slice(11,16);
    message.textContent='';
    render();
    dialog.showModal();
    days.querySelector('[aria-pressed="true"]')?.focus();
  }
  function moveMonth(step){
    month=new Date(Date.UTC(month.getUTCFullYear(),month.getUTCMonth()+step,1));
    render();
  }
  function render(){
    const year=month.getUTCFullYear(),index=month.getUTCMonth();
    const first=new Date(Date.UTC(year,index,1));
    monthLabel.textContent=monthFormat.format(first);
    previous.disabled=isoDay(first).slice(0,7)<=today.slice(0,7);
    days.replaceChildren();
    const offset=(first.getUTCDay()+6)%7;
    for(let i=0;i<42;i++){
      const date=new Date(Date.UTC(year,index,1-offset+i));
      const value=isoDay(date);
      const control=btn(String(date.getUTCDate()),()=>{
        selected=value;
        month=date;
        render();
        days.querySelector('[aria-pressed="true"]')?.focus();
      },days);
      control.setAttribute('aria-label',date.toLocaleDateString('en-IN',{dateStyle:'full',timeZone:'UTC'}));
      control.setAttribute('aria-pressed',String(value===selected));
      control.classList.toggle('other-month',date.getUTCMonth()!==index);
      control.disabled=value<today;
    }
    renderTimes();
  }
  function renderTimes(){
    slots.replaceChildren();
    for(let minutes=0;minutes<1440;minutes+=30){
      const hour=Math.floor(minutes/60);
      const value=String(hour).padStart(2,'0')+':'+String(minutes%60).padStart(2,'0');
      const label=(hour%12||12)+value.slice(2)+(hour<12?' AM':' PM');
      const slot=btn(label,()=>{
        time.value=value;
        renderTimes();
        slots.querySelector('[aria-pressed="true"]')?.focus();
      },slots);
      slot.setAttribute('aria-pressed',String(value===time.value));
      slot.disabled=Date.parse(selected+'T'+value+':00+05:30')<=Date.now();
    }
    apply.disabled=!time.value;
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
  if(title==='Admin orders' && !customer && !drill) {
    el('a','Download orders CSV',view).href='/api/admin/reports/orders.csv';
  }
  if(title==='Coupons'){
    btn('Create coupon',()=>{
      clear('Create coupon','Coupons');
      stepBack(()=>recordList('Coupons','/admin/coupons'),'Coupons');
      const editor=form([['code','text'],['discount','number'],['minimum','number'],['expiry','hidden']],async values=>{
        if(!values.expiry)throw Error('Select the coupon expiry date and time.');
        await api('/admin/coupons','POST',{
          code:values.code,
          discount_paise:Math.round(Number(values.discount)*100),
          minimum_subtotal_paise:Math.round(Number(values.minimum)*100),
          expires_at:values.expiry
        });
        await recordList('Coupons','/admin/coupons');
        $('message').textContent='Coupon created.';
      });
      editor.className='product-editor';
      for(const [name,label] of [['code','Coupon code'],['discount','Discount (₹)'],['minimum','Minimum shopping subtotal (₹)'],['expiry','Expires at']]){
        const field=editor.elements[name];
        const wrapper=document.createElement('label');
        wrapper.textContent=label;
        field.before(wrapper);
        wrapper.append(field);
      }
      for(const name of ['discount','minimum']){
        Object.assign(editor.elements[name],{min:name==='minimum'?'0':'0.01',max:'10000000',step:'0.01'});
      }
      couponExpiryPicker(editor.elements.expiry);
      editor.elements.minimum.value='0';
      editor.elements.code.maxLength=80;
      editor.querySelector('button').textContent='Save coupon';
    },view);
  }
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
  let data;
  if(drill?.legacyPacking){
    const rows=await confirmedDeliveryOrders();
    data={items:rows.slice((page-1)*10,page*10),total:rows.length};
  } else {
    data=await api(local ? path : endpoint+'?'+params);
  }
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
    if(title==='Inventory') el('th','Actions',head).scope='col';
    const body=el('tbody','',table);
    rows.forEach((row,index)=>{
      const tr=el('tr','',body);
      tr.className=index%2===0?'record-row record-row-odd':'record-row';
      if(title==='Inventory') inventoryStockDot(row,tr);
      const [first,...rest]=columns;
      const firstCell=el('td','',tr);
      for(const key of rest) {
        const cell=el('td',title==='Admin orders'&&key==='Status'?orderStatusLabel(row.Status,row.Fulfillment):displayValue(key,row[key]),tr);
        if(title==='Admin orders' && key==='customer_name' && row.customer_is_guest) cell.append(' (guest)');
        if(title==='Admin orders' && key==='DeliveryAddress') appendDeliveryMap(row,cell);
      }
      if(title==='Inventory') inventoryActions(row,el('td','',tr),()=>reload());
      const detailRow=el('tr','',body);
      detailRow.className='record-detail-row';
      detailRow.hidden=true;
      const detailCell=el('td','',detailRow);
      detailCell.colSpan=head.cells.length;
      const details=el('div','',detailCell);
      details.className='record-detail-panel';
      details.id='admin-record-details-'+index;
      let loadDetails;
      async function toggle() {
        detailRow.hidden=!detailRow.hidden;
        control.setAttribute('aria-expanded',String(!detailRow.hidden));
        if(!detailRow.hidden) await loadDetails?.();
      }
      const label=displayValue(first,row[first]);
      const control=btn(label,toggle,firstCell);
      control.className='record-row-toggle';
      control.setAttribute('aria-label','Toggle details for '+label);
      control.setAttribute('aria-controls',details.id);
      control.setAttribute('aria-expanded','false');
      tr.onclick=event=>{
        if(!event.target.closest('button, a, input, select, textarea, label')) run(toggle);
      };
      if(title==='Customers') {
        loadDetails=customerDetails(row,details,()=>recordList(title,path,page,search,null,row.id,false,drill),tr);
        if(row.id===openCustomerId) {
          void toggle();
          control.focus();
        }
      } else if(title==='Admin orders') {
        loadDetails=adminOrderDetails(row,details,()=>reload());
      } else if(title==='Payments') {
        loadDetails=adminOrderDetails({id:row.OrderID},details,()=>reload());
      } else {
        displayDetails(row,details);
      }
    });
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
