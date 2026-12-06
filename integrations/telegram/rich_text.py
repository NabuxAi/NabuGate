"""Text-only Markdown -> Telegram native Rich HTML and safe legacy HTML.

Never pass model-generated HTML, remote media, links with hidden destinations,
buttons, or Telegram mentions as markup. Only known tags are constructed here.
"""
import html
import re
import unicodedata

MAX_OUTPUT_CHARS = 16000
MAX_OUTPUT_BYTES = 30000
INLINE = re.compile(r"(`[^`\n]+`|\*\*[^*\n]+\*\*|__[^_\n]+__|~~[^~\n]+~~|(?<!\w)\*[^*\n]+\*|(?<!\w)_[^_\n]+_(?!\w))")
LINK = re.compile(r"!?\[([^\]\n]*)\]\(([^)\n]*)\)")
HEADING = re.compile(r"^\s{0,3}(#{1,6})\s+(.+?)\s*$")
ITEM = re.compile(r"^\s{0,8}((?:[-+*])|(?:[0-9۰-۹٠-٩]{1,4}[.)]))\s+(.+)$")
FENCE = re.compile(r"^\s{0,3}```([a-zA-Z0-9_+.-]{0,24})\s*$")
TABLE_SEP = re.compile(r"^\s*\|?\s*:?-{3,}:?\s*(?:\|\s*:?-{3,}:?\s*)+\|?\s*$")

def bounded_text(text):
    # The native rich limit is 32768 characters; also bound UTF-8 payload size.
    text=str(text).replace("\r\n","\n").replace("\r","\n").strip()
    text="".join(c for c in text if c in "\n\t" or ord(c)>=32)
    if len(text)<=MAX_OUTPUT_CHARS and len(text.encode("utf8"))<=MAX_OUTPUT_BYTES:
        return text
    return text[:MAX_OUTPUT_CHARS-60].encode("utf8")[:MAX_OUTPUT_BYTES-120].decode("utf8","ignore").rstrip()+"\n\n… [Output limit reached]"

def rtl(text):
    for c in text:
        direction=unicodedata.bidirectional(c)
        if direction in ("R","AL"):return True
        if direction=="L":return False
    return False

def inline_html(text):
    # A link/media description is rendered visibly, without creating arbitrary
    # destinations or initiating media downloads. Raw HTML is always escaped.
    def render_link(m):
        label,url=m.group(1),m.group(2)
        return label+(" ("+url+")" if url else "")
    def plain(value):return html.escape(LINK.sub(render_link,value),quote=False)
    out=[]
    start=0
    for m in INLINE.finditer(text):
        out.append(plain(text[start:m.start()]))
        value=m[0]
        if value.startswith("`"): tag,n="code",1
        elif value.startswith(("**","__")):tag,n="b",2
        elif value.startswith("~~"):tag,n="s",2
        else:tag,n="i",1
        out.append("<"+tag+">"+html.escape(value[n:-n],quote=False)+"</"+tag+">")
        start=m.end()
    out.append(plain(text[start:]))
    return "".join(out)

def split_plain(s,limit=1700):
    # At most 3400 UTF-16 code units even for all supplementary characters.
    while len(s)>limit:
        end=s.rfind(" ",0,limit+1)
        if end<limit//2:end=limit
        yield s[:end]
        s=s[end:]
    if s:yield s

def rich_and_legacy(text,header=""):
    text=bounded_text(text)
    blocks=[]
    legacy=[]
    if header:
        safe=html.escape(header,quote=False)
        blocks.append("<p><b>"+safe+"</b></p>")
        legacy.append(("<b>"+safe+"</b>\n\n",len(header.encode("utf-16-le"))//2+2))
    def add_legacy(value,code=False,bold=False,prefix=""):
        for part in split_plain(value):
            safe=html.escape(part,quote=False) if code else inline_html(part)
            if code:safe="<pre>"+safe+"</pre>"
            elif bold:safe="<b>"+html.escape(part,quote=False)+"</b>"
            legacy.append((html.escape(prefix,quote=False)+safe+"\n",len((prefix+part+"\n").encode("utf-16-le"))//2))
            prefix=""
    lines=text.splitlines()
    i=0
    while i<len(lines):
        line=lines[i]
        if not line.strip():
            legacy.append(("\n",1));i+=1;continue
        fence=FENCE.match(line)
        if fence:
            i+=1;content=[]
            while i<len(lines) and not re.match(r"^\s{0,3}```\s*$",lines[i]):
                content.append(lines[i]);i+=1
            if i<len(lines):i+=1
            code="\n".join(content)
            if code:
                cls=' class="language-'+fence[1]+'"' if fence[1] else ""
                blocks.append("<pre><code"+cls+">"+html.escape(code,quote=False)+"</code></pre>")
                add_legacy(code,code=True)
            continue
        h=HEADING.match(line)
        if h:
            level=len(h[1]);blocks.append(f"<h{level}>"+inline_html(h[2])+f"</h{level}>")
            add_legacy(h[2],bold=True);i+=1;continue
        if "|" in line and i+1<len(lines) and TABLE_SEP.match(lines[i+1]):
            rows=[line];i+=2
            while i<len(lines) and "|" in lines[i] and lines[i].strip():
                rows.append(lines[i]);i+=1
            cells=[[v.strip() for v in row.strip().strip("|").split("|")] for row in rows]
            if all(1<len(row)<=20 for row in cells) and len(rows)<=50:
                blocks.append("<table>"+"".join("<tr>"+"".join(
                    "<"+("th" if j==0 else "td")+">"+inline_html(v)+"</"+("th" if j==0 else "td")+">" for v in row)+"</tr>"
                    for j,row in enumerate(cells))+"</table>")
            else:
                blocks.append("<pre>"+html.escape("\n".join(rows),quote=False)+"</pre>")
            for row in cells:add_legacy(" | ".join(row))
            continue
        item=ITEM.match(line)
        if item:
            ordered=item[1][0].isdigit();tag="ol" if ordered else "ul";items=[]
            while i<len(lines):
                m=ITEM.match(lines[i])
                if not m or m[1][0].isdigit()!=ordered:break
                items.append("<li>"+inline_html(m[2])+"</li>")
                add_legacy(m[2],prefix=(m[1]+" " if ordered else "• "))
                i+=1
            blocks.append("<"+tag+">"+"".join(items)+"</"+tag+">")
            continue
        if line.lstrip().startswith(">"):
            quote=[]
            while i<len(lines) and lines[i].lstrip().startswith(">"):
                quote.append(lines[i].lstrip()[1:].lstrip());i+=1
            blocks.append("<blockquote><p>"+"<br/>".join(inline_html(x) for x in quote)+"</p></blockquote>")
            for q in quote:add_legacy(q,prefix="› ")
            continue
        if re.fullmatch(r"\s*(?:-{3,}|\*{3,}|_{3,})\s*",line):
            blocks.append("<hr/>");add_legacy("────────");i+=1;continue
        blocks.append("<p>"+inline_html(line)+"</p>")
        add_legacy(line);i+=1
    # Cap structured block count conservatively. Do not drop remaining text.
    if len(blocks)>150 or text.count("\n")>350:
        blocks=["<p><b>"+html.escape(header,quote=False)+"</b></p>"] if header else []
        blocks.append("<pre>"+html.escape(text,quote=False)+"</pre>")
    parts=[];current=[];units=0
    for markup,n in legacy:
        if current and units+n>3700:
            part="".join(current).strip()
            if part:parts.append(part)
            current=[];units=0
        current.append(markup);units+=n
    if current and "".join(current).strip():parts.append("".join(current).strip())
    if not parts:parts=["…"]
    return {"html":"".join(blocks) or "<p>…</p>","is_rtl":rtl(text),"skip_entity_detection":True},parts

def visible_rich(value,depth=0):
    # Only text-bearing RichBlock/RichText fields; never expose internal URLs,
    # identifiers, coordinates, attachment IDs or user objects to the model.
    if depth>16:return ""
    if isinstance(value,str):return value[:MAX_OUTPUT_CHARS]
    if isinstance(value,list):
        return "\n".join(visible_rich(v,depth+1) for v in value[:500])[:MAX_OUTPUT_CHARS]
    if isinstance(value,dict):
        if "text" in value:
            t=value["text"]
            if isinstance(t,list):return "".join(visible_rich(v,depth+1) for v in t[:500])[:MAX_OUTPUT_CHARS]
            return visible_rich(t,depth+1)
        for k in ("blocks","items","cells","rows","caption","alternative_text","expression"):
            if k in value:return visible_rich(value[k],depth+1)
    return ""
