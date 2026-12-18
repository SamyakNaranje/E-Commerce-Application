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


let razorpayCheckoutScript;
function loadRazorpayCheckout() {
  if(window.Razorpay)return Promise.resolve();
  if(!razorpayCheckoutScript)razorpayCheckoutScript=new Promise((resolve,reject)=>{
    const script=document.createElement('script');
    script.src='https://checkout.razorpay.com/v1/checkout.js';
    script.onload=()=>window.Razorpay?resolve():reject(Error('Razorpay Checkout is unavailable.'));
    script.onerror=()=>{script.remove();reject(Error('Could not load Razorpay Checkout. Please try again.'));};
    document.head.append(script);
  }).catch(error=>{razorpayCheckoutScript=undefined;throw error;});
  return razorpayCheckoutScript;
}

function razorpayPaymentActions(api,path,lifecycle={}) {
  return {
    start:()=>api(path+'/razorpay/start','POST',{}),
    verify:response=>api(path+'/razorpay/verify','POST',response),
    status:()=>api(path+'/razorpay/status','POST',{}),
    ...lifecycle,
  };
}

function showUPIPaymentStatus(parent, load, submitReference, razorpay) {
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
  let gatewayBusy = false;
  let latest;
  let lastRemoteCheck = 0;
  const money = new Intl.NumberFormat('en-IN',{style:'currency',currency:'INR'});

  function add(parent, tag, text) {
    const element = document.createElement(tag);
    element.textContent = text;
    parent.append(element);
    return element;
  }

  function render(details) {
    latest=details;
    const {payment} = details;
    const receipt = payment.upi_transaction;
    const gateway=payment.gateway==='razorpay';
    const state = details.razorpay_available ? 'razorpay-payable' : details.upi_uri ? 'payable' : payment.Status;
    const next = JSON.stringify([state,details.upi_uri,details.pay_by,details.payment_message,payment.Reference,payment.razorpay_payment_id]);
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
      add(status,'h3',gateway && details.order_status==='cancelled'?'Payment received after cancellation.':'Thank you! Payment received.');
      add(status,'p',money.format(payment.AmountPaise/100)+' · Order #'+payment.OrderID);
      if(payment.Reference) add(status,'p','Transaction reference '+payment.Reference);
      if(payment.razorpay_payment_id) add(status,'p','Razorpay payment ID '+payment.razorpay_payment_id);
      if(gateway && details.order_status==='cancelled') add(status,'p','Contact Beauty Hub for refund review.');
      if(receipt?.verified_at) add(status,'p',new Date(receipt.verified_at).toLocaleString('en-IN'));
      return;
    }
    status.className = 'upi-waiting';
    if(state==='cancelled') {
      finished = true;
      add(status,'p','This order’s payment window has closed. If you already paid, contact the shop with your order number and UPI transaction reference.');
      if(gateway && razorpay && details.razorpay_order_started) {
        const reconcile=add(content,'button','Check Razorpay payment status');
        reconcile.type='button';
        reconcile.onclick=async()=>{
          reconcile.disabled=true;
          try {await razorpay.status();finished=false;renderedState=undefined;await refresh(true);}
          catch(error){feedback.textContent=error.message;}
          finally {reconcile.disabled=false;}
        };
      }
      return;
    }
    if(state==='submitted'){
      add(status,'p',gateway?'Razorpay payment is awaiting confirmation.':'Payment reference received. Verification pending.');
    } else if(state==='razorpay-payable' && razorpay) {
      add(status,'p','Payment pending');
      add(content,'h3','Pay '+money.format(payment.AmountPaise/100)+' with UPI');
      const pay=add(content,'button','Pay securely with Razorpay');
      pay.type='button';pay.className='button';
      pay.onclick=async()=>{
        if(gatewayBusy)return;
        gatewayBusy=true;pay.disabled=true;feedback.textContent='';
        const release=()=>{gatewayBusy=false;pay.disabled=false;razorpay.afterClose?.();};
        try {
          if(latest.razorpay_order_started) {
            const state=await razorpay.status();
            if(state.status==='paid'||state.status==='submitted'){release();await refresh(true);return;}
          }
          await loadRazorpayCheckout();
          const order=await razorpay.start();
          if(!parent.isConnected){release();return;}
          const checkout=new window.Razorpay({
            key:order.key, order_id:order.order_id, amount:order.amount, currency:order.currency,
            name:'Beauty Hub', description:'Order #'+payment.OrderID, timeout:order.timeout,
            prefill:{name:order.name||'',contact:order.contact?'+91'+order.contact:''},
            theme:{color:'#762941'},
            config:{display:{blocks:{upi:{name:'Pay using UPI',instruments:[{method:'upi'}]}},sequence:['block.upi'],preferences:{show_default_blocks:false}}},
            handler:async response=>{
              feedback.textContent='Verifying your payment…';
              try {await razorpay.verify(response);feedback.textContent='';}
              catch(error){feedback.textContent=error.message+' Check payment status before paying again.';}
              finally {release();await refresh(true);}
            },
            modal:{ondismiss:async()=>{
              release();
              try {await razorpay.status();await refresh(true);}
              catch(error){feedback.textContent=error.message;}
            }}
          });
          razorpay.beforeOpen?.();
          checkout.open();
        } catch(error){release();feedback.textContent=error.message;}
      };
      if(details.pay_by)add(content,'p','Pay by '+new Date(details.pay_by).toLocaleTimeString('en-IN',{hour:'numeric',minute:'2-digit'})+'.');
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
    check.onclick = async()=>{
      if(gateway && razorpay && latest.razorpay_order_started) {
        check.disabled=true;
        try {await razorpay.status();feedback.textContent='';}
        catch(error){feedback.textContent=error.message;}
        finally {check.disabled=false;}
      }
      await refresh(true);
    };
  }

  async function refresh(force = false) {
    if(busy || finished || !parent.isConnected) return;
    clearTimeout(timer);
    if(!document.hidden || force) {
      busy = true;
      try {
        let details = await load();
        if(razorpay && details.payment.gateway==='razorpay' && details.payment.Status==='submitted' && details.razorpay_order_started && Date.now()-lastRemoteCheck>15000) {
          lastRemoteCheck=Date.now();
          await razorpay.status();
          details=await load();
        }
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
