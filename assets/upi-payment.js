'use strict';

function renderUpiPayment(parent, details) {
  const uri = details.upi_uri;
  if (!uri?.startsWith('upi://pay?')) return;
  const amount = new Intl.NumberFormat('en-IN',{style:'currency',currency:'INR'})
    .format(details.payment.AmountPaise/100);
  const heading = document.createElement('h3');
  heading.textContent = 'Pay '+amount+' with UPI';
  const qr = qrcode(0,'M');
  qr.addData(uri);
  qr.make();
  const image = document.createElement('img');
  image.src = qr.createDataURL(6,24);
  image.alt = 'UPI payment QR for '+amount;
  image.style.cssText = 'display:block;max-width:100%;height:auto';
  const id = document.createElement('p');
  id.textContent = 'UPI ID: '+details.upi_id;
  const link = document.createElement('a');
  link.className = 'button';
  link.href = uri;
  link.textContent = 'Open UPI app';
  parent.append(heading,image,id,link);
}
