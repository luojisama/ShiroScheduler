"""Summarize the latest local diagnostic windows. No app names or contents."""
import csv
from pathlib import Path
from collections import Counter
from statistics import mean

root = Path(__file__).resolve().parent/"dist"

def rows(prefix):
    path = max(root.glob(prefix+"-*.csv"))
    with path.open(encoding="utf-8-sig") as f:
        return list({int(r["Time"]):r for r in csv.DictReader(f)}.values())

def summarize():
    m=rows("meter")
    if len(m)<2: return
    seconds=int(m[-1]["Time"])-int(m[0]["Time"])
    energy=sum((int(a["Charge"])-int(b["Charge"]))*(int(a["Voltage"])+int(b["Voltage"]))/2e12 for a,b in zip(m,m[1:]))
    print("Elapsed",seconds,"seconds, energy",round(energy,4),"Wh, battery mean",round(energy*3600/seconds,3),"W")
    print("Last 300 s display",m[-1]["Average"],"W; states",Counter(r["Status"] for r in m))
    data=rows("session")
    print("Scenes",Counter(r["Scene"] for r in data))
    print("Profiles",Counter((r["Mode"],r["Level"]) for r in data))
    for key in ["Temp","Watts","Busy","GPU","Applied"]:
        values=[float(r[key]) for r in data if r["Status"]!="off" and float(r[key])>=0]
        if values: print(key, "min",min(values),"sample mean",round(mean(values),2),"max",max(values))

if __name__=="__main__":
    summarize()
