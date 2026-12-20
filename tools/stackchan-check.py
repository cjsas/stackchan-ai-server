"""Offline, read-only StackChan NVS metadata check. No serial or network access."""
from pathlib import Path
import struct, zlib

def check(data):
    if len(data)!=16384:
        raise SystemExit('Unexpected NVS size')
    rows=[]
    for n in range(4):
        p=data[n*4096:(n+1)*4096]
        if p==b'\xff'*4096:
            print(n,'blank');continue
        state,seq=struct.unpack_from('<II',p)
        if zlib.crc32(p[4:28],0xffffffff)!=int.from_bytes(p[28:32],'little'):
            print(n,'unrecognized header');continue
        bitmap=int.from_bytes(p[32:64],'little')
        i=0
        while i<126:
            if bitmap>>(2*i)&3!=2:
                i+=1;continue
            e=p[64+i*32:96+i*32]
            if not 1<=e[2]<=126-i or zlib.crc32(e[:4]+e[8:],0xffffffff)!=int.from_bytes(e[4:8],'little'):
                raise SystemExit('Unexpected entry, stop; page '+str(n))
            rows.append((e[0],e[1],e[8:24].split(b'\0')[0],e[24]))
            i+=e[2]
        tail=0
        for j in reversed(range(126)):
            if (bitmap>>(2*j)&3)!=3 or p[64+j*32:96+j*32]!=b'\xff'*32:
                break
            tail+=1
        print(n,'state',hex(state),'seq',seq,'unused tail',tail)
    wifi={v for ns,t,k,v in rows if ns==0 and t==1 and k==b'wifi'}
    print('wifi namespaces:',len(wifi),'ota_url entries:',sum(ns in wifi and k==b'ota_url' for ns,t,k,v in rows))

if __name__=='__main__':
    with (Path.home()/'stackchan-factory.bin').open('rb') as f:
        if f.seek(0,2)!=16777216: raise SystemExit('Unexpected backup size')
        f.seek(0x9000)
        check(f.read(0x4000))
