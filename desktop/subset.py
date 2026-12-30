"""Regenerate the bundled OFL UI fonts after editing Chinese strings."""
import pathlib, sys
from fontTools.ttLib import TTFont
from fontTools import subset
from fontTools.varLib.instancer import instantiateVariableFont
root = pathlib.Path(__file__).parent
text = "".join(p.read_text(encoding="utf8") for p in root.glob("*.go"))
chars = set(range(32,127)) | {ord(x) for x in text if ord(x)>=0x3000}
for name, weight in (("regular",450),("bold",690)):
    f = TTFont(sys.argv[1])
    opts = subset.Options()
    opts.name_IDs = ["*"]
    sub = subset.Subsetter(options=opts)
    sub.populate(unicodes=chars)
    sub.subset(f)
    instantiateVariableFont(f, {"wght": weight}, inplace=True)
    f.save(root / (name + ".ttf"))
