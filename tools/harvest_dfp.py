#!/usr/bin/env python3
"""Harvest public vendor device packs (Keil CMSIS-Pack DFP) into TileMCU SDK packs.

Usage:
  python tools/harvest_dfp.py [--only GigaDevice] [--skip NXP,...]

The script downloads the official vendor .pack files listed in Keil's public
pack index, keeps device headers, CMSIS system sources, startup assembly and
linker/scatter files, and writes sdks/<vendor>-dfp/manifest.json so the
TileMCU generator can emit a real vendor-SDK project for every covered part.
"""
import argparse
import concurrent.futures
import hashlib
import json
import os
import re
import sys
import time
import urllib.request
import xml.etree.ElementTree as ET
import zipfile
from collections import defaultdict

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SDK_ROOT = os.path.join(ROOT, "sdks")
CACHE = os.path.join(os.environ.get("TEMP", "/tmp"), "tilemcu_dfp_cache")
INDEX_URL = "https://www.keil.com/pack/index.pidx"

# Keil pack vendor -> (TileMCU catalog vendor, SDK id prefix)
VENDOR_MAP = {
    "ABOV": ("ABOV", "abov"),
    "AmbiqMicro": ("Ambiq", "ambiq"),
    "AnalogDevices": ("Analog Devices", "adi"),
    "Cmsemicon": ("CMSemicon", "cmsemicon"),
    "Cypress": ("Cypress", "cypress"),
    "FMD": ("Fudan Microelectronics", "fudan"),
    "FMSH": ("Fudan Microelectronics", "fmsh"),
    "Geehy": ("Geehy", "geehy"),
    "GigaDevice": ("GigaDevice", "gigadevice"),
    "Holtek": ("Holtek", "holtek"),
    "HDSC": ("Huada Semiconductor", "huada"),
    "Infineon": ("Infineon", "infineon"),
    "Microchip": ("Microchip", "microchip"),
    "MindMotion": ("MindMotion", "mindmotion"),
    "NSING": ("Nations Technologies", "nsing"),
    "NordicSemiconductor": ("Nordic Semiconductor", "nordic"),
    "Nuvoton": ("Nuvoton", "nuvoton"),
    "NXP": ("NXP", "nxp"),
    "Puya": ("Puya Semiconductor", "puya"),
    "RaspberryPi": ("Raspberry Pi", "raspberrypi"),
    "Renesas": ("Renesas", "renesas"),
    "SILAN": ("Silan Micro", "silan"),
    "SiliconLabs": ("Silicon Labs", "silabs"),
    "Sinowealth": ("SinoWealth", "sinowealth"),
    "SONiX": ("Sonix", "sonix"),
    "TexasInstruments": ("Texas Instruments", "ti"),
    "Toshiba": ("Toshiba", "toshiba"),
    "STMicroelectronics": ("STMicroelectronics", "stdfp"),
    "Megawin": ("KungFu", "megawin"),
}

KEEP_EXT = {".h", ".c", ".s", ".S", ".inc", ".ld", ".sct", ".icf", ".a", ".lib", ".pdsc", ".txt", ".md", ".rtf", ".pdf", ".html", ".htm", ".xml"}
LEGAL_KEYWORDS = ("license", "licence", "notice", "copying", "copyright", "eula", "patents", "legal", "readme", "release_notes", "sla0")
SKIP_PARTS = ("/examples/", "/example/", "/boards/", "/documentation/", "/utilities/", "/flash/", "/svd/", "/debug/", "/rte/")
MAX_FILE = 12 * 1024 * 1024


def is_legal_file(name):
    base = os.path.basename(name).lower()
    if base.endswith(".pdsc") or base == "package.xml":
        return True
    ext = os.path.splitext(base)[1]
    if ext not in ("", ".txt", ".md", ".html", ".htm", ".rtf", ".pdf", ".xml"):
        return False
    return any(kw in base for kw in LEGAL_KEYWORDS)


def file_sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def pack_selected(vendor, name):
    low = name.lower()
    if vendor == "NXP":
        return low.endswith("_dfp")
    if vendor in ("SiliconLabs", "Renesas"):
        return "dfp" in low
    if vendor == "NordicSemiconductor":
        return "dfp" in low or "device" in low
    if vendor == "Infineon":
        return "_dfp" in low or low.startswith(("psoc", "xmc", "airoc", "tle98", "t2g"))
    if vendor == "Cypress":
        return "dfp" in low
    if vendor in ("GigaDevice", "Geehy", "MindMotion", "ABOV", "Holtek", "HDSC", "NSING", "Puya", "SILAN", "SONiX", "Sinowealth", "Toshiba", "TexasInstruments", "Microchip", "FMSH", "FMD", "AmbiqMicro", "AnalogDevices", "RaspberryPi"):
        return "_dfp" in low
    if vendor == "Nuvoton":
        return low.endswith("_dfp") or name == "NuMicro_DFP"
    if vendor == "Cmsemicon":
        return True
    return True


def parse_index():
    path = os.path.join(CACHE, "index.pidx")
    os.makedirs(CACHE, exist_ok=True)
    if not os.path.exists(path) or time.time() - os.path.getmtime(path) > 86400 * 7:
        print("Downloading Keil pack index...", flush=True)
        urllib.request.urlretrieve(INDEX_URL, path)
    root = ET.parse(path).getroot()
    # One latest version per (vendor, pack name)
    best = {}
    for p in root.findall(".//pdsc"):
        v = p.get("vendor", "")
        if v not in VENDOR_MAP:
            continue
        n = p.get("name", "")
        if not pack_selected(v, n):
            continue
        ver = p.get("version", "0")
        def vkey(s):
            return [int(x) if x.isdigit() else 0 for x in re.split(r"[.\-]", s)]
        key = (v, n)
        if key not in best or vkey(ver) > vkey(best[key].get("version", "0")):
            best[key] = p
    return list(best.values())


def download_pack(p):
    vendor, name, version, url = p.get("vendor"), p.get("name"), p.get("version"), p.get("url")
    if not url.endswith("/"):
        url += "/"
    fn = f"{vendor}.{name}.{version}.pack"
    path = os.path.join(CACHE, fn)
    if os.path.exists(path) and os.path.getsize(path) > 0:
        return path
    full = url + fn
    tmp = path + ".part"
    last_err = None
    for attempt in range(2):
        try:
            req = urllib.request.Request(full, headers={"User-Agent": "Mozilla/5.0 TileMCU-SDK-Harvester/1.0"})
            with urllib.request.urlopen(req, timeout=60) as r, open(tmp, "wb") as f:
                while True:
                    chunk = r.read(256 * 1024)
                    if not chunk:
                        break
                    f.write(chunk)
            os.replace(tmp, path)
            return path
        except Exception as e:
            last_err = e
            time.sleep(0.5)
    # curl fallback handles vendors that reject Python's TLS/HTTP client
    import subprocess
    try:
        subprocess.run(["curl.exe", "-fL", "--max-time", "90", "-A", "Mozilla/5.0", "-o", tmp, full],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if os.path.exists(tmp) and os.path.getsize(tmp) > 0:
            os.replace(tmp, path)
            return path
    except Exception as e:
        last_err = e
    raise last_err if last_err else RuntimeError("download failed")


def gen_gcc_startup(arm_text, target_name):
    """Build a GNU startup file from the vector labels in a Keil ARM startup."""
    labels = []
    for line in arm_text.splitlines():
        s = line.strip()
        # Keil ARMASM: "DCD Handler", GNU: ".word Handler", IAR: "DC32 Handler"
        m = re.match(r"^(?:DCD|\.word|DC32|\.long)\s+([A-Za-z_][A-Za-z0-9_]*)", s, re.I)
        if not m:
            continue
        lab = m.group(1)
        if re.match(r"^(0x[0-9a-fA-F]+|__initial_sp|__stack|initial_sp|Stack_Top|Image\$\$Limit|__Vectors|__main)$", lab, re.I):
            continue
        labels.append(lab)
    if len(labels) < 8:
        labels = ["Reset_Handler", "NMI_Handler", "HardFault_Handler", "MemManage_Handler", "BusFault_Handler", "UsageFault_Handler", "SVC_Handler", "DebugMon_Handler", "PendSV_Handler", "SysTick_Handler"]
    out = ["/* GNU startup generated from vendor startup vectors for %s */" % target_name,
           ".syntax unified", ".thumb", "", ".global g_pfnVectors", ".global Reset_Handler", "",
           ".section .isr_vector,\"a\",%progbits", "g_pfnVectors:"]
    out.append("  .word _estack")
    seen = set()
    for lab in labels:
        if lab == "Reset_Handler":
            out.append("  .word Reset_Handler")
            seen.add(lab)
        elif lab not in seen:
            out.append("  .word " + lab)
            seen.add(lab)
    out += ["", ".section .text.Reset_Handler", ".weak Reset_Handler", ".type Reset_Handler, %function",
            "Reset_Handler:", "  ldr r0, =_estack", "  mov sp, r0", "  bl SystemInit", "  bl main", "  b .", ".size Reset_Handler, .-Reset_Handler", "",
            ".section .text.Default_Handler,\"ax\",%progbits", "Default_Handler:", "  b Default_Handler", ""]
    for lab in seen:
        if lab != "Reset_Handler":
            out += [".weak " + lab, ".thumb_set " + lab + ",Default_Handler", ""]
    return "\n".join(out)


def parse_pdsc(z, pdsc_name):
    raw = z.read(pdsc_name).decode("utf-8", "replace")
    try:
        root = ET.fromstring(raw.encode("utf-8"))
    except Exception:
        root = ET.fromstring(raw.replace("\r", "").encode("utf-8"))
    devices = {}
    for dev in root.iter("device"):
        dn = dev.get("Dname")
        if not dn:
            continue
        comp = dev.find("compile")
        hdr = comp.get("header", "") if comp is not None else ""
        define = comp.get("define", "") if comp is not None else ""
        flash = 0
        ram = 0
        for mem in dev.findall("memory"):
            try:
                sz = int(mem.get("size", "0"), 0) // 1024
            except Exception:
                sz = 0
            mid = (mem.get("id") or "").upper()
            if "IROM" in mid or mid.startswith("ROM"):
                flash = max(flash, sz)
            elif "IRAM" in mid or mid.startswith("RAM"):
                ram = max(ram, sz)
        proc = dev.find("processor")
        core = proc.get("Dcore", "") if proc is not None else ""
        devices[dn] = {"header": hdr.replace("\\", "/").lstrip("./"), "define": define.strip(),
                       "flash": flash, "ram": ram, "core": core}
    # Family-level defaults
    defaults = {}
    for fam in root.iter("family"):
        comp = fam.find("compile")
        if comp is not None:
            defaults[fam.get("Dfamily", "")] = comp.get("header", "")
    return devices


def choose_startup(startups, dname, define):
    low = [s.lower() for s in startups]
    tokens = []
    for tok in re.split(r"[^a-z0-9]+", (define + " " + dname).lower()):
        if len(tok) >= 2:
            tokens.append(tok)
    # scoring by path/filename substring overlap and long common prefix
    dn = dname.lower()
    best, best_score = "", -1
    for s, sl in zip(startups, low):
        base = os.path.basename(sl)
        stem = re.sub(r"^startup[_-]?", "", base).rsplit(".", 1)[0]
        score = 0
        if stem and dn.startswith(stem[:max(4, len(stem) - 3)]):
            score += 40
        # common prefix characters between stem and device name
        cp = 0
        for a, b in zip(stem, dn):
            if a != b:
                break
            cp += 1
        score += cp * 5
        for tok in tokens:
            if tok in ("define", "stdperiph", "driver", "use") or len(tok) < 3:
                continue
            if tok in sl:
                score += len(tok) * 2
        # density hints (md/hd/xd/cl) often only exist in filename
        for hint in ("xl", "ld", "md", "hd", "xd", "cl", "hd", "m0", "m3", "m4", "m7", "f0", "f1", "f2", "f3", "f4", "g0", "g1", "l0", "l4"):
            if ("_" + hint) in sl or ("_" + hint + ".") in sl:
                if hint in (define + " " + dn).lower():
                    score += 18
        if score > best_score or (score == best_score and s < best):
            best, best_score = s, score
    return best if best_score > 0 and best else (startups[0] if startups else "")


def harvest_pack(p, verbose=False):
    vendor = p.get("vendor")
    name = p.get("name")
    version = p.get("version")
    cat_vendor, prefix = VENDOR_MAP[vendor]
    try:
        path = download_pack(p)
    except Exception as e:
        if verbose:
            print(f"  [skip download] {vendor}/{name}: {e}", flush=True)
        return None
    try:
        z = zipfile.ZipFile(path)
        names = z.namelist()
    except Exception as e:
        if verbose:
            print(f"  [bad zip] {vendor}/{name}: {e}", flush=True)
        return None
    pdscs = [n for n in names if n.lower().endswith(".pdsc") and "/" not in n]
    if not pdscs:
        return None
    try:
        devices = parse_pdsc(z, pdscs[0])
    except Exception as e:
        if verbose:
            print(f"  [bad pdsc] {vendor}/{name}: {e}", flush=True)
        return None
    if not devices:
        return None

    pack_id = re.sub(r"[^a-zA-Z0-9]+", "-", name).strip("-").lower()
    pack_id = prefix + "-" + pack_id
    dest = os.path.join(SDK_ROOT, pack_id)
    mf_path = os.path.join(dest, "manifest.json")
    if os.path.exists(mf_path):
        try:
            with open(mf_path, encoding="utf-8") as f:
                old = json.load(f)
            if old.get("targets"):
                return pack_id, len(old["targets"])
        except Exception:
            pass
    os.makedirs(dest, exist_ok=True)

    kept = []
    license_files = []
    include_dirs = set()
    startups = []
    for n in names:
        if n.endswith("/"):
            continue
        low = "/" + n.lower()
        legal = is_legal_file(n)
        if not legal and any(part in low for part in SKIP_PARTS):
            continue
        ext = os.path.splitext(n)[1]
        if not legal and ext not in KEEP_EXT and ext.lower() not in (".s", ".c", ".h"):
            continue
        info = z.getinfo(n)
        if info.file_size <= 0 or info.file_size > MAX_FILE:
            continue
        # only keep source-like files or license/notice/readme/pdsc; avoid random examples
        if not legal:
            if ext.lower() == ".c" and any(x in low for x in ("/test/", "/tests/", "/project/", "/sample", "/template")):
                continue
            if ext.lower() in (".txt", ".md", ".rtf", ".pdf", ".html", ".htm", ".xml"):
                continue
        data = z.read(n)
        dst = os.path.join(dest, n)
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        with open(dst, "wb") as f:
            f.write(data)
        kept.append(n)
        if legal:
            license_files.append(n.replace("\\", "/"))
        if ext.lower() == ".h":
            include_dirs.add(os.path.dirname(n).replace("\\", "/"))
        if ext.lower() in (".s", ".S") and ("startup" in low or "/source/arm/" in low or "/arm/" in low or "/gcc/" in low or "/iar/" in low):
            if not any(x in low for x in ("/gcc/", "/iar/", "/ac6/", "/ac5/", "/iar_")):
                startups.append(n)

    # Generate GNU startup files from ARM startup vectors.
    for s in startups:
        try:
            arm_txt = z.read(s).decode("utf-8", "ignore")
        except Exception:
            continue
        base = os.path.basename(s)
        stem = re.sub(r"^startup[_-]?", "", os.path.splitext(base)[0]) or os.path.splitext(base)[0]
        gdir = os.path.join(dest, "startup", "gcc")
        os.makedirs(gdir, exist_ok=True)
        gp = os.path.join(gdir, "startup_" + stem.lower() + ".s")
        if not os.path.exists(gp):
            with open(gp, "w", encoding="utf-8") as f:
                f.write(gen_gcc_startup(arm_txt, stem))

    # Build targets from PDSC devices. Keep every Dname so picker names resolve.
    targets = {}
    for dn, info in devices.items():
        hdr = info["header"]
        # PDSC headers sometimes use different slashes / casing; verify exists.
        hpath = os.path.join(dest, hdr.replace("/", os.sep)) if hdr else ""
        if hdr and not os.path.exists(hpath):
            # try case-insensitive resolution
            found = ""
            low_h = hdr.lower()
            for k in kept:
                if k.lower() == low_h:
                    found = k
                    break
            if not found:
                base = os.path.basename(hdr).lower()
                for k in kept:
                    if k.lower().endswith("/" + base) or k.lower() == base:
                        found = k
                        break
            hdr = found
        su = choose_startup(startups, dn, info["define"])
        gsu = ""
        if su:
            base = os.path.basename(su)
            stem = re.sub(r"^startup[_-]?", "", os.path.splitext(base)[0]) or os.path.splitext(base)[0]
            gpath = "startup/gcc/startup_" + stem.lower() + ".s"
            if os.path.exists(os.path.join(dest, gpath)):
                gsu = gpath
        targets[dn] = {
            "device": dn,
            "header": hdr,
            "defines": info["define"],
            "core": info["core"],
            "flash_kb": info["flash"],
            "ram_kb": info["ram"],
            "arm_startup": su,
            "gcc_startup": gsu,
        }

    inc_dirs = sorted(d for d in include_dirs if d)
    upstream_url = (p.get("url") or "")
    if upstream_url and not upstream_url.endswith("/"):
        upstream_url += "/"
    upstream_url = upstream_url + f"{vendor}.{name}.{version}.pack"
    manifest = {
        "id": pack_id,
        "name": f"{vendor} {name}",
        "vendor": cat_vendor,
        "series": "",
        "description": f"{vendor} 官方 CMSIS-Pack 设备支持包（{name} {version}）",
        "license": "See vendor LICENSE in pack",
        "source": upstream_url,
        "upstream_url": upstream_url,
        "upstream_version": version or "",
        "upstream_sha256": file_sha256(path),
        "license_files": sorted(set(license_files)),
        "excluded_dirs": [s.strip("/") for s in SKIP_PARTS],
        "arch": "cmsis-dfp",
        "hal_family": "cmsis-dfp",
        "include_dirs": inc_dirs,
        "targets": targets,
    }
    with open(os.path.join(dest, "manifest.json"), "w", encoding="utf-8") as f:
        json.dump(manifest, f, ensure_ascii=False, separators=(",", ":"))
    if verbose:
        print(f"  {pack_id}: {len(targets)} devices, {len(kept)} files", flush=True)
    return pack_id, len(targets)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--only", default="")
    ap.add_argument("--skip", default="")
    ap.add_argument("--jobs", type=int, default=6)
    args = ap.parse_args()
    os.makedirs(SDK_ROOT, exist_ok=True)
    packs = parse_index()
    only = set(x.strip() for x in args.only.split(",") if x.strip())
    skip = set(x.strip() for x in args.skip.split(",") if x.strip())
    if only:
        packs = [p for p in packs if p.get("vendor") in only]
    if skip:
        packs = [p for p in packs if p.get("vendor") not in skip]
    print(f"Selected {len(packs)} packs from {len(set(p.get('vendor') for p in packs))} vendors", flush=True)
    ok = 0
    devices = 0
    t0 = time.time()
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.jobs) as ex:
        futs = {ex.submit(harvest_pack, p, True): p for p in packs}
        for i, fut in enumerate(concurrent.futures.as_completed(futs), 1):
            r = fut.result()
            if r:
                ok += 1
                devices += r[1]
            if i % 20 == 0 or i == len(packs):
                print(f"[{i}/{len(packs)}] packs={ok} devices={devices} elapsed={time.time()-t0:.0f}s", flush=True)
    print(f"Done: {ok}/{len(packs)} packs, {devices} devices in {time.time()-t0:.0f}s")


if __name__ == "__main__":
    main()