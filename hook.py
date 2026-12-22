# Injected by unbotch: on an uncaught exception, save the local variables of the
# frame that crashed. Runs in the user's process, so it must never raise.
import os, sys

_here = os.path.dirname(os.path.abspath(__file__))
sys.path[:] = [p for p in sys.path if os.path.abspath(p or ".") != _here]
sys.modules.pop("sitecustomize", None)
try:
    import sitecustomize  # the real one, if this Python has it
except ImportError:
    pass

_prev = sys.excepthook


def _hook(tp, val, tb):
    try:
        import json, re
        frame = None
        t = tb
        while t is not None:
            f = t.tb_frame.f_code.co_filename
            if (frame is None or ("site-packages" not in f and not f.startswith("<")
                                  and not f.startswith(os.path.dirname(os.__file__)))):
                frame = (t.tb_frame, t.tb_lineno)
            t = t.tb_next
        out = {"type": tp.__name__, "msg": str(val)[:300], "locals": []}
        if frame:
            out["file"], out["line"] = frame[0].f_code.co_filename, frame[1]
            line = ""
            try:
                import linecache
                line = linecache.getline(out["file"], out["line"])
            except Exception:
                pass
            used = set(re.findall(r"[A-Za-z_]\w*", line))
            for k, v in frame[0].f_locals.items():
                if k.startswith("__") or k not in used:
                    continue
                if callable(v) or type(v).__name__ == "module":
                    continue
                if re.search(r"pass|secret|token|key|auth|cred", k, re.I):
                    r = "(hidden)"
                else:
                    try:
                        r = repr(v)
                    except Exception:
                        r = "(unprintable)"
                    if len(r) > 90:
                        r = r[:87] + "..."
                out["locals"].append([k, type(v).__name__, r])
        with open(os.environ["UNBOTCH_OUT"], "w", encoding="utf-8") as fh:
            json.dump(out, fh)
    except Exception:
        pass
    _prev(tp, val, tb)


if os.environ.get("UNBOTCH_OUT"):
    sys.excepthook = _hook
