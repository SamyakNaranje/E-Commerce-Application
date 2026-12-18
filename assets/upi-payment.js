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
  const card=document.createElement('div');
  card.className='upi-scan-card';
  const info=document.createElement('div');
  const instructions=document.createElement('p');
  instructions.textContent='After paying, save your UPI reference below. The shop will verify the payment.';
  info.append(heading,instructions,id,link);
  card.append(image,info);
  parent.append(card);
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

function onlinePaymentLabel(method){
  return ({upi:'UPI',card:'Debit/Credit Cards',wallet:'Wallets',netbanking:'Netbanking'})[method] || 'Online payment';
}

function settleGuestCart(orderId,paid){
  const key='bh-pending-'+orderId;
  const snapshot=sessionStorage.getItem(key);
  if(!snapshot)return;
  if(paid){
    const items=JSON.parse(snapshot);
    const cart=JSON.parse(sessionStorage.getItem('beauty-hub-guest-cart')||'[]');
    for(const item of items){
      const row=cart.find(x=>x.product.id===item.product_id);
      if(row)row.quantity-=item.quantity;
    }
    sessionStorage.setItem('beauty-hub-guest-cart',JSON.stringify(cart.filter(x=>x.quantity>0)));
  }
  sessionStorage.removeItem(key);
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
  content.className='upi-actions';
  parent.replaceChildren(status,content,feedback);
  let renderedState;
  let timer;
  let busy = false;
  let finished = false;
  let refreshRequested = false;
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
    const method=payment.Method;
    const label=onlinePaymentLabel(method);
    const receipt = payment.upi_transaction;
    const gateway=payment.gateway==='razorpay';
    const state = details.razorpay_available ? 'razorpay-payable' : details.upi_uri ? 'payable' : payment.Status;
    const next = JSON.stringify([state,details.upi_uri,details.pay_by,details.payment_message,payment.Reference,payment.razorpay_payment_id,payment.refund_status,payment.razorpay_refund_id,details.order_status]);
    if(next===renderedState)return;
    renderedState = next;
    content.replaceChildren();
    status.replaceChildren();
    if(state==='paid'){
      feedback.textContent='';
      finished = !['queued','pending'].includes(payment.refund_status);
      if(activeCheckout && typeof activeCheckout.close==='function') {
        try {activeCheckout.close();} catch { /* Payment is already verified by the server. */ }
      }
      releaseGateway?.();
      const lateCapture=['cancelled','payment_expired'].includes(details.order_status);
      status.className = lateCapture?'upi-complete razorpay-review':'upi-complete razorpay-success';
      if(lateCapture){
        add(status,'h3','Payment received after cancellation');
      } else {
        const mark=add(status,'span','👍');
        mark.className='upi-complete-mark';
        mark.setAttribute('aria-hidden','true');
        add(status,'h3','Payment Done & Order Placed');
      }
      if(gateway) {
        const refundText={
          queued:'Full refund queued. You do not need to pay again.',
          pending:'Razorpay is processing your full refund.',
          processed:'Razorpay has processed your full refund.',
          failed:'The refund failed. Contact Beauty Hub with your refund ID.'
        };
        add(status,'p',lateCapture?(refundText[payment.refund_status] || 'Contact Beauty Hub for refund review.'):'Your payment has been verified by Razorpay.');
        add(status,'p',money.format(payment.AmountPaise/100)).className='razorpay-paid-amount';
        const summary=add(status,'dl','');summary.className='razorpay-receipt';
        for(const [label,value] of [[lateCapture?'Checkout number':'Order number','#'+payment.OrderID],['Payment method',label+' via Razorpay'],['Payment status','Captured'],['Refund ID',payment.razorpay_refund_id],['Razorpay payment ID',payment.razorpay_payment_id],['Bank reference / UTR',payment.Reference?.startsWith('RAZORPAY-')?'':payment.Reference],['Verified on',receipt?.verified_at?new Date(receipt.verified_at).toLocaleString('en-IN'):'']]) {
          if(value){add(summary,'dt',label);add(summary,'dd',value);}
        }
      } else {
        add(status,'p',money.format(payment.AmountPaise/100)+(lateCapture?' · Checkout #':' · Order #')+payment.OrderID);
        if(payment.Reference)add(status,'p','Transaction reference '+payment.Reference);
        if(receipt?.verified_at)add(status,'p',new Date(receipt.verified_at).toLocaleString('en-IN'));
      }
      if(!status.dataset.reported){
        status.dataset.reported='true';
        settleGuestCart(payment.OrderID,!lateCapture);
        razorpay?.onPaid?.(details);
      }
      return;
    }
    status.className = 'upi-waiting';
    if(state==='cancelled') {
      settleGuestCart(payment.OrderID,false);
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
      feedback.textContent='';
      if(gateway){
        add(status,'p','Razorpay payment is awaiting confirmation.');
      } else {
        status.className='upi-waiting upi-saved';
        add(status,'strong','✓ UPI reference saved');
        add(status,'p','Checkout #'+payment.OrderID+' · '+money.format(payment.AmountPaise/100));
        add(status,'p','Reference: '+payment.Reference);
        add(status,'p','The shop will verify the bank credit and place your order. Please do not pay again.');
        razorpay?.onSubmitted?.();
      }
    } else if(state==='razorpay-payable' && razorpay) {
      status.className='upi-waiting';
      const card=add(content,'div','');card.className='razorpay-pay-card';
      add(card,'span',label+' via Razorpay').className='razorpay-pay-label';
      add(card,'h3',money.format(payment.AmountPaise/100)).className='razorpay-pay-amount';
      add(card,'p','Checkout #'+payment.OrderID+' · Secure checkout via Razorpay');
      const pay=add(card,'button','Pay with '+label);
      pay.type='button';pay.className='button full razorpay-pay-button';
      if(method==='upi')add(card,'p','Scan the dynamic QR code or pay with your UPI app on your phone.').className='razorpay-pay-hint';
      pay.onclick=async()=>{
        if(gatewayBusy||finished)return;
        gatewayBusy=true;pay.disabled=true;feedback.textContent='';
        pay.textContent='Opening Razorpay…';
        const release=()=>{
          if(!gatewayBusy)return;
          gatewayBusy=false;activeCheckout=undefined;releaseGateway=undefined;
          pay.disabled=false;pay.textContent='Pay with '+label;razorpay.afterClose?.();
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
            config:{display:{blocks:{chosen:{name:'Pay using '+label,instruments:[{method}]}},sequence:['block.chosen'],preferences:{show_default_blocks:false}}},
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
      if(payment.Reference)razorpay?.onReferenceRejected?.();
      renderUpiPayment(content,details);
      const alreadyPaid = add(content,'div','');
      alreadyPaid.className='upi-proof';
      add(alreadyPaid,'strong','Already paid?');
      add(alreadyPaid,'p','Copy the UPI reference from the transaction details in your payment app.');
      if(payment.Reference)add(alreadyPaid,'p','The previous reference could not be verified. Check the number before submitting again.');
      const form = add(alreadyPaid,'form','');
      const label = add(form,'label','UPI transaction ID or UTR');
      const input = add(label,'input','');
      input.required = true;
      input.autocomplete='off';
      input.placeholder='Enter your transaction ID or UTR';
      input.minLength = 6;
      input.maxLength = 100;
      const submit = add(form,'button','Save reference for verification');
      submit.type = 'submit';
      form.onsubmit = async event => {
        event.preventDefault();
        submit.disabled = true;
        submit.textContent='Saving…';
        feedback.textContent = '';
        try {
          const saved=await submitReference(input.value.trim());
          if(saved?.status==='submitted' && !finished && form.isConnected){
            render({...details,upi_uri:null,payment:{...payment,Status:'submitted',Reference:saved.reference || input.value.trim()}});
          }
          await refresh(true);
        } catch(error) {
          if(!finished) {
            feedback.textContent = error.message;
            await refresh(true);
          }
        } finally {
          submit.disabled = false;
          submit.textContent='Save reference for verification';
        }
      };
      if(details.pay_by) add(content,'p','Pay by '+new Date(details.pay_by).toLocaleTimeString('en-IN',{hour:'numeric',minute:'2-digit'})+'.');
    } else {
      add(status,'p',details.payment_message || 'Waiting for payment confirmation.');
    }
    const check = add(content,'button','Check payment status');
    check.type = 'button';
    if(razorpay?.cancel && state==='razorpay-payable'){
      const cancel=add(content,'button','Cancel payment & return to cart');
      cancel.type='button';
      cancel.className='cancel-online';
      cancel.onclick=async()=>{
        if(gatewayBusy||finished)return;
        cancel.disabled=true;
        payLock(true);
        try {
          if(latest.razorpay_order_started){
            const result=await razorpay.status();
            if(result.status!=='pending'){await refresh(true);return;}
          }
          await razorpay.cancel();
          finished=true;
        } catch(error){feedback.textContent=error.message;await refresh(true);}
        finally{cancel.disabled=false;payLock(false);}
      };
      function payLock(value){const btn=content.querySelector('.razorpay-pay-card button');if(btn)btn.disabled=value;}
    }
    check.className='button full razorpay-check-button';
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
    if(finished || !parent.isConnected) return;
    if(busy){
      if(force)refreshRequested=true;
      return;
    }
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
        if(parent.isConnected && !refreshRequested) {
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
    if(refreshRequested){
      refreshRequested=false;
      return refresh(true);
    }
    if(parent.isConnected && !finished)timer=setTimeout(refresh,latest?.payment.Status==='submitted'?3000:5000);
  }

  status.textContent = 'Checking payment status…';
  return refresh(true);
}
