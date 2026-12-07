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


function showUPIPaymentStatus(parent, load, submitReference) {
  const status = document.createElement('div');
  status.setAttribute('role','status');
  status.setAttribute('aria-live','polite');
  const content = document.createElement('div');
  const feedback = document.createElement('p');
  feedback.setAttribute('role','status');
  parent.replaceChildren(status,content,feedback);
  let renderedState;
  let timer;
  let busy = false;
  let finished = false;
  const money = new Intl.NumberFormat('en-IN',{style:'currency',currency:'INR'});

  function add(parent, tag, text) {
    const element = document.createElement(tag);
    element.textContent = text;
    parent.append(element);
    return element;
  }

  function render(details) {
    const {payment} = details;
    const receipt = payment.upi_transaction;
    const state = details.upi_uri ? 'payable' : payment.Status;
    const next = JSON.stringify([state,details.upi_uri,details.pay_by,details.payment_message,payment.Reference]);
    if(next===renderedState)return;
    renderedState = next;
    content.replaceChildren();
    status.replaceChildren();
    if(state==='paid'){
      finished = true;
      status.className = 'upi-complete';
      const check = add(status,'span','✓');
      check.className = 'upi-complete-mark';
      check.setAttribute('aria-hidden','true');
      add(status,'strong','Done');
      add(status,'h3','Thank you! Payment received.');
      add(status,'p',money.format(payment.AmountPaise/100)+' · Order #'+payment.OrderID);
      if(payment.Reference) add(status,'p','Transaction reference '+payment.Reference);
      if(receipt?.verified_at) add(status,'p',new Date(receipt.verified_at).toLocaleString('en-IN'));
      return;
    }
    status.className = 'upi-waiting';
    if(state==='cancelled') {
      finished = true;
      add(status,'p','This order’s payment window has closed. If you already paid, contact the shop with your order number and UPI transaction reference.');
      return;
    }
    if(state==='submitted'){
      add(status,'p','Payment reference received. Verification pending.');
    } else if(state==='payable'){
      add(status,'p','Payment pending');
      const alreadyPaid = add(content,'details','');
      add(alreadyPaid,'summary','Already paid? Submit your UPI reference');
      add(alreadyPaid,'p','Find the UPI transaction ID or UTR in your payment app. Submit it once so the shop can verify your payment.');
      const form = add(alreadyPaid,'form','');
      const label = add(form,'label','UPI transaction ID or UTR');
      const input = add(label,'input','');
      input.required = true;
      input.minLength = 6;
      input.maxLength = 100;
      const submit = add(form,'button','Submit reference');
      submit.type = 'submit';
      form.onsubmit = async event => {
        event.preventDefault();
        submit.disabled = true;
        feedback.textContent = '';
        try {
          await submitReference(input.value.trim());
          await refresh(true);
        } catch(error) {
          if(!finished) feedback.textContent = error.message;
        } finally {
          submit.disabled = false;
        }
      };
      renderUpiPayment(content,details);
      if(details.pay_by) add(content,'p','Pay by '+new Date(details.pay_by).toLocaleTimeString('en-IN',{hour:'numeric',minute:'2-digit'})+'.');
    } else {
      add(status,'p',details.payment_message || 'Waiting for payment confirmation.');
    }
    const check = add(content,'button','Check payment status');
    check.type = 'button';
    check.onclick = () => refresh(true);
  }

  async function refresh(force = false) {
    if(busy || finished || !parent.isConnected) return;
    clearTimeout(timer);
    if(!document.hidden || force) {
      busy = true;
      try {
        const details = await load();
        if(parent.isConnected) {
          render(details);
          if(feedback.dataset.error==='refresh'){
            feedback.textContent = '';
            delete feedback.dataset.error;
          }
        }
      } catch(error) {
        feedback.dataset.error = 'refresh';
        feedback.textContent = error.message + ' We will check again automatically.';
      } finally {
        busy = false;
      }
    }
    if(parent.isConnected && !finished)timer=setTimeout(refresh,5000);
  }

  status.textContent = 'Checking payment status…';
  return refresh(true);
}
