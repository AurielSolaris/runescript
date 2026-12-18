  //@section html
  function htmlEscape(s) {
    return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&#34;").replace(/'/g, "&#39;");
  }
  std.html = {
    escape: htmlEscape,
    attribute: s => '"' + htmlEscape(s) + '"',
    paragraph: s => "<p>" + htmlEscape(s) + "</p>",
    code: s => "<code>" + htmlEscape(s) + "</code>",
  };
  //@end
