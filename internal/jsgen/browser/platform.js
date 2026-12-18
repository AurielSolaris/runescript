  function ownedListener(target, event, callback, site) {
    const owner = rx.owner;
    if (!owner) fail(CODES.domValue, site, "listener requires a component or effect");
    const handler = () => within(owner, () => domUntrack(callback, site));
    target.addEventListener(event, handler);
    const cancel = () => target.removeEventListener(event, handler);
    owner.cleanup.push(cancel);
    return cancel;
  }
  const windowWidth = () => window.innerWidth;
  const windowHeight = () => window.innerHeight;
  const windowPixelRatio = () => window.devicePixelRatio || 1;
  const windowURL = () => window.location.href;
  const windowScrollX = () => window.scrollX;
  const windowScrollY = () => window.scrollY;
  const windowScrollTo = (x,y) => window.scrollTo(x,y);
  const windowOnResize = (fn,site) => ownedListener(window, "resize", fn, site);
  const windowOnScroll = (fn,site) => ownedListener(window, "scroll", fn, site);
  const documentTitle = () => document.title;
  function documentSetTitle(value) { document.title = value; }
  const documentHidden = () => document.hidden;
  const documentOnVisibility = (fn,site) => ownedListener(document, "visibilitychange", fn, site);
  function documentFind(selector, site) {
    try { return document.querySelector(selector); }
    catch (error) { fail(CODES.domValue, site, "invalid selector: " + selector); }
  }
  const documentExists = (selector,site) => documentFind(selector,site) !== null;
  function documentQuery(selector,site) {
    const node = documentFind(selector,site);
    if (!node) fail(CODES.domValue, site, "no element matches " + selector);
    return node;
  }
  const historyLength = () => window.history.length;
  const historyBack = () => window.history.back();
  const historyForward = () => window.history.forward();
  const historyGo = n => window.history.go(n);
  function historyChange(value, replace, site) {
    try {
      if (replace) window.history.replaceState(null, "", value);
      else window.history.pushState(null, "", value);
    } catch (error) { fail(CODES.domValue, site, "history update failed: " + error.message); }
  }
  const historyPush = (value,site) => historyChange(value,false,site);
  const historyReplace = (value,site) => historyChange(value,true,site);
  const historyOnPop = (fn,site) => ownedListener(window, "popstate", fn, site);
  function storageAccess(action, site) {
    try { return action(); }
    catch (error) { fail(CODES.domValue, site, "storage operation failed: " + error.message); }
  }
  const storageGet = (key, fallback, site) => storageAccess(() => window.localStorage.getItem(key) ?? fallback, site);
  const storageSet = (key, value, site) => storageAccess(() => window.localStorage.setItem(key, value), site);
  const storageHas = (key, site) => storageAccess(() => window.localStorage.getItem(key) !== null, site);
  const storageRemove = (key, site) => storageAccess(() => window.localStorage.removeItem(key), site);
  const storageSessionGet = (key, fallback, site) => storageAccess(() => window.sessionStorage.getItem(key) ?? fallback, site);
  const storageSessionSet = (key, value, site) => storageAccess(() => window.sessionStorage.setItem(key, value), site);
  const storageSessionHas = (key, site) => storageAccess(() => window.sessionStorage.getItem(key) !== null, site);
  const storageSessionRemove = (key, site) => storageAccess(() => window.sessionStorage.removeItem(key), site);
  const clipboardAvailable = () => typeof navigator !== "undefined" && !!navigator.clipboard;
  function clipboardTask(task, done, site) {
    const owner = rx.owner;
    let live = true;
    const cancel = () => { live = false; };
    if (owner) {
      if (!owner.tasks) owner.tasks = new Set();
      owner.tasks.add(cancel);
    }
    const deliver = (ok,value) => {
      if (owner) owner.tasks.delete(cancel);
      if (live) within(owner, () => domUntrack(() => done(ok, value, site), site));
    };
    let result;
    try { result = task(); }
    catch (error) { result = Promise.reject(error); }
    Promise.resolve(result).then(value => deliver(true, value || ""), error => deliver(false, String(error)));
  }
  const clipboardReadText = (done,site) => clipboardTask(() => navigator.clipboard.readText(),done,site);
  const clipboardWriteText = (text,done,site) => clipboardTask(() => navigator.clipboard.writeText(text),done,site);
