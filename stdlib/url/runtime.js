  //@section url
  function urlDecode(s) {
    try { return decodeURIComponent(s); }
    catch (error) { throw new Fault("ArgumentError", "invalid UTF-8 or percent escape in URL component"); }
  }
  const urlParts = s => /^(?:([a-zA-Z][a-zA-Z0-9+.\-]*):)?(?:\/\/([^/?#]*))?([^?#]*)(?:\?([^#]*))?(?:#([\s\S]*))?$/.exec(s);
  std.url = {
    encode: s => encodeURIComponent(s).replace(/[!'()*]/g, c => "%" + c.charCodeAt(0).toString(16).toUpperCase()),
    decode: urlDecode,
    scheme: s => (urlParts(s)[1] || "").toLowerCase(),
    authority: s => urlParts(s)[2] || "",
    path: s => urlParts(s)[3],
    query: s => urlParts(s)[4] || "",
    fragment: s => urlParts(s)[5] || "",
    param(s, key) {
      for (const pair of (urlParts(s)[4] || "").split("&")) {
        if (!pair) continue;
        const [name, ...values] = pair.replace(/\+/g, " ").split("=");
        if (urlDecode(name) === key) return urlDecode(values.join("="));
      }
      return "";
    },
  };
  //@end
