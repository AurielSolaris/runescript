  function domProvide(key, value, site) {
    if (!rx.owner) fail(CODES.domValue, site, "provide requires a component");
    if (!rx.owner.context) rx.owner.context = new Map();
    rx.owner.context.set(key, value);
  }
  const domProvideSignal = (key, cell, site) => domProvide(key, cell, site);
  function domContext(key, fallback) {
    for (let s = rx.owner; s; s = s.parent) {
      if (s.context && s.context.has(key)) {
        const value = s.context.get(key);
        return typeof value === "string" ? value : value.get();
      }
    }
    return fallback;
  }
  function domCompose(component, setup, site) {
    if (!rx.owner) fail(CODES.domValue, site, "compose requires a component");
    const frame = scope(rx.owner);
    frame.slots = new Map();
    return within(frame, () => {
      frame.configuring = true;
      try { setup(site); } finally { frame.configuring = false; }
      return component(site);
    });
  }
  function domNamed(name, component, site) {
    const frame = rx.owner;
    if (!frame || !frame.configuring) fail(CODES.domValue, site, "slot registration requires compose");
    if (frame.slots.has(name)) fail(CODES.domValue, site, "duplicate slot: " + name);
    frame.slots.set(name, component);
  }
  const domChild = (component,site) => domNamed("",component,site);
  function slotLookup(name) {
    for (let s = rx.owner; s; s = s.parent) {
      if (s.slots) return s.slots.get(name);
    }
    return null;
  }
  const domHasSlot = name => !!slotLookup(name);
  function domSlot(name, site) {
    const component = slotLookup(name);
    if (!component) fail(CODES.domValue, site, "missing slot: " + (name || "children"));
    return component(site);
  }
  const domChildren = site => domSlot("",site);
