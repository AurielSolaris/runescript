package content;
use "std:markdown";
use "std:url";

protected int main() {
    string link = "/docs?q=" + url.encode("A+B & C");
    trace(link);
    trace(url.param(link, "q"));
    trace(markdown.text("Hello **RuneScript**"));
    Array<string> titles = markdown.headings("# First\n## Next");
    trace(titles[1]);
    // The HTML renderer ends its output with a newline.
    trace(markdown.html("# Intro"));
    trace(url.path(link));
    return 0;
}
