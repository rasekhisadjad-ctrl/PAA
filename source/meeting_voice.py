"""Offline Persian text-to-speech worker. Audio weights are supplied by the operator."""
import json
import os
import re
import sys
import wave
from pathlib import Path

os.environ.update(HF_HUB_OFFLINE="1", TRANSFORMERS_OFFLINE="1", HF_HUB_DISABLE_TELEMETRY="1")
digits = "صفر یک دو سه چهار پنج شش هفت هشت نه".split()
teens = "ده یازده دوازده سیزده چهارده پانزده شانزده هفده هجده نوزده".split()
tens = ["", "", "بیست", "سی", "چهل", "پنجاه", "شصت", "هفتاد", "هشتاد", "نود"]
hundreds = ["", "صد", "دویست", "سیصد", "چهارصد", "پانصد", "ششصد", "هفتصد", "هشتصد", "نهصد"]
letters = "اِی بی سی دی ای اِف جی اِچ آی جِی کِی اِل اِم اِن اُ پی کیو آر اِس تی یو وی دابلیو ایکس وای زِد".split()
terms = {"api":"ای پی آی","swagger":"سواگر","openapi":"اوپن ای پی آی","iban":"آی بَن",
         "get":"گِت","post":"پُست","status":"اِستاتوس","review":"ریویو","balance":"بَلَنس",
         "payment":"پِیمِنت","account":"اَکاونت","token":"توکن","service":"سرویس"}

def number(raw):
    if len(raw) > 12 or raw.startswith("0"):
        return " ".join(digits[int(ch)] for ch in raw)
    n = int(raw)
    parts = []
    for scale, unit in [(10**9,"میلیارد"),(10**6,"میلیون"),(1000,"هزار")]:
        group, n = divmod(n, scale)
        if group:
            parts.append(number(str(group)) + " " + unit)
    if n >= 100:
        parts.append(hundreds[n//100])
        n %= 100
    if n >= 20:
        parts.append(tens[n//10])
        n %= 10
    if n:
        parts.append(teens[n-10] if n >= 10 else digits[n])
    return " و ".join(parts) or digits[0]

def spoken(word):
    word = word.translate(str.maketrans("۰۱۲۳۴۵۶۷۸۹٠١٢٣٤٥٦٧٨٩يك", "01234567890123456789یک"))
    word = re.sub(r"(?<=[a-z])(?=[A-Z])"," ",word)
    word = re.sub(r"(?<=\d)[,٬](?=\d{3}(?:[,٬]|\D|$))","",word)
    word = re.sub(r"(?<=\d)[.٫](?=\d)"," ممیز ",word)
    word = re.sub(r"(?<!\w)-(?=\d)"," منفی ",word).replace("%"," درصد ").replace("٪"," درصد ")
    def expand(m):
        v=m.group()
        if v.isdigit():
            return " "+number(v)+" "
        return " "+terms.get(v.lower(), " ".join(letters[ord(c)-65] for c in v.upper()))+" "
    return " ".join(re.sub(r"[a-zA-Z]+|[0-9]+",expand,word).replace("‌"," ").split())

def generate(model, tok, text, path, torch, np):
    # For character-level models map original word boundaries to encoded token offsets.
    words=text.split()
    normalized=[tok.prepare_for_tokenization(spoken(w))[0].strip() for w in words]
    if sum(map(len,normalized))>12000:
        raise ValueError("utterance too long")
    starts=[]
    shapes=[]
    chunks=[]
    begin=0
    while begin<len(words):
        end=begin
        size=0
        while end<len(words) and size+len(normalized[end])+1<=240:
            size+=len(normalized[end])+1
            end+=1
            if size>95 and words[end-1].endswith(("؟","!",".")):
                break
        if end==begin:
            raise ValueError("word too long")
        chunks.append(normalized[begin:end])
        begin=end
    rate=model.config.sampling_rate
    offset=0
    aligned=True
    with wave.open(path,"wb") as out:
        out.setparams((1,2,rate,0,"NONE","NONE"))
        for parts in chunks:
            phrase=""
            positions=[]
            for part in parts:
                if part and phrase:
                    phrase+=" "
                positions.append(len(phrase))
                phrase+=part
            if not phrase:
                starts.extend([offset*1000//rate]*len(parts))
                continue
            # Some Persian vocabularies use an ordinary letter as the blank
            # symbol. Encode the normalized characters before interleaving blanks.
            ids=tok.convert_tokens_to_ids(list(phrase))
            if tok.add_blank:
                tokens=[0]*(2*len(ids)+1)
                tokens[1::2]=ids
                ids=tokens
            inputs={"input_ids":torch.tensor([ids]),"attention_mask":torch.ones(1,len(ids),dtype=torch.long)}
            frames=[]
            def timing(_module,_args,log_durations):
                counts=torch.ceil(torch.exp(log_durations)/model.speaking_rate)
                frames.extend(counts.reshape(-1).long().tolist())
            hook=model.duration_predictor.register_forward_hook(timing)
            try:
                with torch.inference_mode():
                    audio=model(**inputs).waveform[0].cpu().numpy()
            finally:
                hook.remove()
            if not np.isfinite(audio).all() or offset+len(audio)>rate*360:
                raise ValueError("invalid speech")
            if len(frames)==len(phrase)*(2 if tok.add_blank else 1)+int(tok.add_blank) and sum(frames)>0:
                cumulative=np.cumsum([0]+frames)
                # Sample the original character durations on the audio timeline.
                # Empty/unsupported characters never create a new spoken syllable.
                stride=2 if tok.add_blank else 1
                boundaries=cumulative[::stride][:len(phrase)]
                while len(shapes)<3001 and (len(shapes)*40+20)*rate < (offset+len(audio))*1000:
                    sample=(len(shapes)*40+20)*rate/1000-offset
                    char=phrase[max(0,int(np.searchsorted(boundaries,sample*cumulative[-1]/len(audio),side="right"))-1)]
                    shapes.append("1" if char in "بپم" else "2" if char in "اآعَ" else
                                  "3" if char in "وُ" else "4" if char in "یِ" else
                                  "5" if char in "ف" else "0")
                for pos in positions:
                    n=int(cumulative[pos*(2 if tok.add_blank else 1)])
                    starts.append((offset+len(audio)*n//sum(frames))*1000//rate)
            else:
                aligned=False
            out.writeframes((np.clip(audio,-1,1)*32767).astype("<i2").tobytes())
            offset+=len(audio)
        if not offset:
            raise ValueError("empty")
    return (starts,"".join(shapes) if len(shapes)<=3000 else "") if aligned else ([], "")

def main():
    import numpy as np
    import torch
    from transformers import VitsModel,VitsTokenizer
    torch.set_num_threads(2)
    model_dir=Path(sys.argv[1])
    tok=VitsTokenizer.from_pretrained(model_dir,local_files_only=True)
    model=VitsModel.from_pretrained(model_dir,local_files_only=True,use_safetensors=True).eval()
    for line in sys.stdin.buffer:
        try:
            request=json.loads(line)
            del line
            marks,mouth=generate(model,tok,request["text"],request["path"],torch,np)
            del request
            print(json.dumps({"ok":True,"marks":marks,"mouth":mouth}),flush=True)
        except Exception:
            line=request=None
            print('{"ok":false}',flush=True)

if __name__=="__main__":
    main()
