'use strict';
function renderBeautyInvoice(doc, paper) {
  const add=(tag,text,parent,className)=>{
    const element=document.createElement(tag);
    if(text)element.textContent=text;
    if(className)element.className=className;
    parent.append(element);
    return element;
  };
  const money=value=>value?'₹'+Number(value).toLocaleString('en-IN',{minimumFractionDigits:2,maximumFractionDigits:2}):'—';
  paper.classList.add('beauty-invoice');
  const banner=add('header','',paper);
  const brand=add('div','',banner,'invoice-brand');
  add('span','BH',brand,'invoice-monogram').setAttribute('aria-hidden','true');
  add('strong',doc.Seller,brand);
  add('span','by VM Enterprises',brand,'invoice-byline');
  const identity=add('div','',banner,'invoice-identity');
  add('small','Shopping invoice',identity);
  add('b',doc.Number,identity);
  add('span',doc.PaymentStatus,identity,'beauty-invoice-status');
  const content=add('div','',paper,'beauty-invoice-content');
  const facts=add('dl','',content,'beauty-invoice-facts');
  for(const [label,value] of [
    ['Order date (IST)',doc.OrderDate],['Payment recorded (IST)',doc.PaidDate],
    ['Payment method',doc.Payment],['Coupon applied',doc.Coupon||'—'],['Transaction reference',doc.Reference]
  ]) {
    if(!value)continue;
    const fact=add('div','',facts);
    add('dt',label,fact);
    add('dd',value,fact);
  }
  const address=add('section','',content,'beauty-invoice-address');
  add('b',doc.AddressLabel,address);
  add('strong',[doc.Customer,doc.Phone].filter(Boolean).join(' | '),address);
  add('span',doc.Address,address);
  add('h3','Your shopping',content,'beauty-invoice-heading');
  const wrapper=add('div','',content,'beauty-invoice-items');
  const table=add('table','',wrapper);
  const head=add('tr','',add('thead','',table));
  for(const label of ['Item','Qty','MRP','Unit price','Total'])add('th',label,head).scope='col';
  const body=add('tbody','',table);
  for(const item of doc.Items||[]) {
    const row=add('tr','',body);
    for(const value of [item.Name,item.Quantity,money(item.MRP),money(item.UnitPrice),money(item.Total)])add('td',String(value),row);
  }
  if(!doc.MRPTotal)add('p','Savings include coupon discounts and price reductions on items with a recorded MRP.',content,'beauty-invoice-note');
  const summary=add('div','',content,'beauty-invoice-summary');
  const comparison=add('section','',summary,'beauty-invoice-comparison');
  const comparisons=add('dl','',comparison);
  const line=(parent,label,value)=>{
    const row=add('div','',parent);
    add('dt',label,row);
    add('dd',value,row);
  };
  line(comparisons,'MRP total',doc.MRPTotal?money(doc.MRPTotal):'Not available');
  line(comparisons,'Beauty Hub subtotal',money(doc.StoreSubtotal));
  line(comparisons,doc.SavingsLabel,money(doc.Savings));
  const totals=add('dl','',summary,'beauty-invoice-totals');
  for(const total of doc.Totals)line(totals,({Discount:'Coupon discount','Delivery charge':'Delivery'})[total.Label]||total.Label,(total.Label==='Discount'&&Number(total.Value)>0?'−':'')+money(total.Value));
  if(Number(doc.Savings)>0) {
    const savings=add('section','',content,'beauty-invoice-savings');
    const amount=add('strong','',savings);
    const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
    svg.setAttribute('viewBox','0 0 24 24');
    svg.setAttribute('aria-hidden','true');
    const tag=document.createElementNS(svg.namespaceURI,'path');
    tag.setAttribute('d','M2 14 14 2h8v8L10 22Z M18 6a1 1 0 1 1-2 0 1 1 0 1 1 2 0');
    svg.append(tag);
    amount.append(svg,document.createTextNode(money(doc.Savings)));
    add('span','You saved on your shopping!',savings);
  }
  add('footer','Thank you for shopping with '+doc.Seller+'.',content);
}
