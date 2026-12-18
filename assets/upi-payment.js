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
  let gatewayAutoOpened = false;
  let activeCheckout;
  let releaseGateway;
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
    const next = JSON.stringify([state,details.upi_uri,details.pay_by,details.payment_message,payment.Reference,payment.razorpay_payment_id,details.order_status]);
    if(next===renderedState)return;
    renderedState = next;
    content.replaceChildren();
    status.replaceChildren();
    if(state==='paid'){
      finished = true;
      if(activeCheckout && typeof activeCheckout.close==='function') {
        try {activeCheckout.close();} catch { /* Payment is already verified by the server. */ }
      }
      releaseGateway?.();
      const lateCapture=['cancelled','payment_expired'].includes(details.order_status);
      status.className = lateCapture?'upi-complete razorpay-review':gateway?'upi-complete razorpay-success':'upi-complete';
      const check = add(status,'span','✓');
      check.className = 'upi-complete-mark';
      check.setAttribute('aria-hidden','true');
      if(gateway) {
        add(status,'strong',lateCapture?'Payment received':'Payment done');
        add(status,'h3',lateCapture?'Payment received after cancellation':'Order successfully placed');
        add(status,'p',lateCapture?'Contact Beauty Hub for refund review.':'Your payment has been verified by Razorpay.');
        add(status,'p',money.format(payment.AmountPaise/100)).className='razorpay-paid-amount';
        const summary=add(status,'dl','');summary.className='razorpay-receipt';
        for(const [label,value] of [[lateCapture?'Checkout number':'Order number','#'+payment.OrderID],['Payment method','UPI via Razorpay'],['Payment status','Captured'],['Razorpay payment ID',payment.razorpay_payment_id],['Bank reference / UTR',payment.Reference?.startsWith('RAZORPAY-')?'':payment.Reference],['Verified on',receipt?.verified_at?new Date(receipt.verified_at).toLocaleString('en-IN'):'']]) {
          if(value){add(summary,'dt',label);add(summary,'dd',value);}
        }
      } else {
        add(status,'strong','Done');
        add(status,'h3','Thank you! Payment received.');
        add(status,'p',money.format(payment.AmountPaise/100)+' · Order #'+payment.OrderID);
        if(payment.Reference)add(status,'p','Transaction reference '+payment.Reference);
        if(receipt?.verified_at)add(status,'p',new Date(receipt.verified_at).toLocaleString('en-IN'));
      }
      razorpay?.onPaid?.(details);
      return;
    }
    status.className = 'upi-waiting';
    if(state==='cancelled') {
      finished = true;
      if(activeCheckout && typeof activeCheckout.close==='function') {
        try {activeCheckout.close();} catch { /* The local payment reservation has expired. */ }
      }
      releaseGateway?.();
      add(status,'p','This checkout’s payment window has closed. If you already paid, contact the shop with your checkout number and UPI transaction reference.');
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
      status.className='upi-waiting razorpay-pending';
      add(status,'strong','Waiting for secure UPI payment');
      add(status,'p','We will confirm your order automatically when Razorpay verifies the payment.');
      const card=add(content,'div','');card.className='razorpay-pay-card';
      add(card,'span','Payable amount').className='razorpay-pay-label';
      add(card,'h3',money.format(payment.AmountPaise/100)).className='razorpay-pay-amount';
      add(card,'p','Checkout #'+payment.OrderID+' · Secure UPI checkout via Razorpay');
      const pay=add(card,'button','Open Razorpay UPI');
      pay.type='button';pay.className='button full razorpay-pay-button';
      add(card,'p','Scan the dynamic QR code or pay with your UPI app on your phone.').className='razorpay-pay-hint';
      pay.onclick=async()=>{
        if(gatewayBusy||finished)return;
        gatewayBusy=true;pay.disabled=true;feedback.textContent='';
        pay.textContent='Opening Razorpay…';
        const release=()=>{
          if(!gatewayBusy)return;
          gatewayBusy=false;activeCheckout=undefined;releaseGateway=undefined;
          pay.disabled=false;pay.textContent='Open Razorpay UPI';razorpay.afterClose?.();
        };
        releaseGateway=release;
        try {
          if(latest.razorpay_order_started) {
            const state=await razorpay.status();
            if(state.status==='paid'||state.status==='submitted'){release();await refresh(true);return;}
          }
          await loadRazorpayCheckout();
          const order=await razorpay.start();
          if(!parent.isConnected||finished){release();return;}
          const checkout=new window.Razorpay({
            key:order.key, order_id:order.order_id, amount:order.amount, currency:order.currency,
            name:'Beauty Hub', description:'Checkout #'+payment.OrderID, timeout:order.timeout,
            prefill:{name:order.name||'',contact:order.contact?'+91'+order.contact:''},
            theme:{color:'#762941'},
            config:{display:{blocks:{upi:{name:'Pay using UPI',instruments:[{method:'upi'}]}},sequence:['block.upi'],preferences:{show_default_blocks:false}}},
            handler:async response=>{
              if(finished){release();return;}
              feedback.textContent='Verifying your payment…';
              try {await razorpay.verify(response);feedback.textContent='';}
              catch(error){feedback.textContent=error.message+' Check payment status before paying again.';}
              finally {release();await refresh(true);}
            },
            modal:{ondismiss:async()=>{
              release();
              if(finished)return;
              try {await razorpay.status();await refresh(true);}
              catch(error){feedback.textContent=error.message;}
            }}
          });
          activeCheckout=checkout;
          razorpay.beforeOpen?.();
          checkout.open();
        } catch(error){release();feedback.textContent=error.message;}
      };
      if(details.pay_by)add(content,'p','Pay by '+new Date(details.pay_by).toLocaleTimeString('en-IN',{hour:'numeric',minute:'2-digit'})+'.');
      if(razorpay.autoOpen&&!gatewayAutoOpened) {
        gatewayAutoOpened=true;
        queueMicrotask(()=>{if(parent.isConnected&&!finished&&!pay.disabled)pay.click();});
      }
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
    if(gateway)check.className='button full razorpay-check-button';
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
        if(razorpay && details.payment.gateway==='razorpay' && ['pending','submitted'].includes(details.payment.Status) && details.razorpay_order_started && Date.now()-lastRemoteCheck>10000) {
          lastRemoteCheck=Date.now();
          try {await razorpay.status();details=await load();}
          catch(error){feedback.textContent='Waiting for payment confirmation. '+error.message;}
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
