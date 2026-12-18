package demo;
use "std:html";

protected int main() {
    string label = "A & B";
    trace("<p title=" + html.attribute(label) + ">" + html.escape(label) + "</p>");
    trace(html.code("x < 10"));
    trace(html.paragraph("It's safe to show <b> here."));
    return 0;
}
