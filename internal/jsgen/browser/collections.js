  function collectionState(data) {
    const version = signal(0);
    let n = 0;
    const read = () => { version.get(); return data; };
    const changed = () => version.set(++n);
    return { read, changed };
  }
  function signalArray() {
    const items = [];
    const {read, changed} = collectionState(items);
    const check = (index, site) => {
      if (index < 0 || index >= items.length) fail(CODES.domValue, site, "array index out of range: " + index);
    };
    return {
      size: () => read().length,
      values: () => read().slice(),
      get(index,site) { check(index,site); return read()[index]; },
      set(index,value,site) {
        check(index,site);
        if (!Object.is(items[index],value)) { items[index] = value; changed(); }
      },
      push(value) { items.push(value); changed(); },
      removeAt(index,site) { check(index,site); items.splice(index,1); changed(); },
      move(from,to,site) {
        check(from,site); check(to,site);
        if (from !== to) { items.splice(to,0,items.splice(from,1)[0]); changed(); }
      },
      clear() { if (items.length) { items.length = 0; changed(); } },
    };
  }
  function keyedCollection(data) {
    const {read, changed} = collectionState(data);
    const methods = {
      size: () => read().size,
      values: () => Array.from(read().values()),
      has: key => read().has(key),
      remove(key) { if (data.delete(key)) changed(); },
      clear() { if (data.size) { data.clear(); changed(); } },
    };
    return {read, changed, methods};
  }
  function signalMap() {
    const data = new Map();
    const {read,changed,methods} = keyedCollection(data);
    methods.keys = () => Array.from(read().keys());
    methods.get = (key,fallback) => read().has(key) ? data.get(key) : fallback;
    methods.set = (key,value) => {
      if (!data.has(key) || !Object.is(data.get(key),value)) { data.set(key,value); changed(); }
    };
    return methods;
  }
  function signalSet() {
    const data = new Set();
    const {changed,methods} = keyedCollection(data);
    methods.add = key => { if (!data.has(key)) { data.add(key); changed(); } };
    return methods;
  }
