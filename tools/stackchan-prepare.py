#!/usr/bin/env python3
"""Prepare only. No serial access, no flashing. SSH reads the gateway credential into memory."""
from pathlib import Path
import argparse, os, re, struct, subprocess, zlib

def require(ok, message):
    if not ok:
        raise SystemExit('STOP: ' + message)

def crc(data):
    return struct.pack('<I', zlib.crc32(data, 0xffffffff))

def inspect(data):
    require(len(data)==16384, 'NVS length')
    rows=[]
    for n in range(4):
        p=data[n*4096:(n+1)*4096]
        if n==1:
            require(p==b'\xff'*4096, 'reserve page changed')
            continue
        require(struct.unpack_from('<II',p)==(0xfffffffe if n==3 else 0xfffffffc,n), 'page layout changed')
        require(p[28:32]==crc(p[4:28]), 'page CRC')
        bits=int.from_bytes(p[32:64],'little')
        states=[(bits>>(2*i))&3 for i in range(126)]
        i=0
        while i<126:
            if states[i]==0:
                i+=1
                continue
            if states[i]==3:
                break
            require(states[i]==2,'bad bitmap')
            e=p[64+32*i:96+32*i]
            span=e[2]
            require(e[4:8]==crc(e[:4]+e[8:]) and 1<=span<=126-i,'entry CRC or span')
            require(states[i:i+span]==[2]*span,'partial entry')
            rows.append((e[0],e[1],e[8:24].split(b'\0')[0],e[24]))
            i+=span
        require(states[i:]==[3]*(126-i),'bitmap gap')
        if n==3:
            require(i==51 and states[i:]==[3]*75 and p[64+32*i:]==b'\xff'*(32*75),'active page changed')
    ns=[v for a,t,k,v in rows if (a,t,k)==(0,1,b'wifi')]
    require(len(ns)==1 and 0<ns[0]<255,'wifi namespace')
    require(not any(a==ns[0] and k==b'ota_url' for a,t,k,v in rows),'ota_url exists')
    return ns[0]

def prepare(data,key,host):
    ns=inspect(data)
    require(re.fullmatch(b'[0-9a-f]{64}',key),'invalid device key')
    value=b'https://'+host.encode()+b'/xiaozhi/ota/'+key+b'/\0'
    require(97<=len(value)<=128,'URL length')
    entry=bytearray(struct.pack('<BBBBI16sHH4s',ns,0x21,5,255,0,b'ota_url',len(value),65535,crc(value)))
    entry[4:8]=crc(entry[:4]+entry[8:])
    page=bytearray(data[-4096:]); start=64+51*32
    page[start:start+160]=entry+value.ljust(128,b'\xff')
    for i in range(51,56):
        page[32+i//4] &= ~(1<<(2*(i%4)))
    require(len(page)==4096 and all((x&y)==y for x,y in zip(data[-4096:],page)), 'invalid page delta')
    return bytes(page)

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('host',help='Gateway DNS name, without scheme or port')
    parser.add_argument('user',help='SSH user')
    args=parser.parse_args()
    require(re.fullmatch(r'[a-zA-Z_][a-zA-Z0-9_-]*',args.user),'SSH user')
    require('.' in args.host and all(re.fullmatch(r'[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?',part) for part in args.host.split('.')),'DNS name')
    os.umask(0o077)
    h=Path.home(); data=(h/'stackchan-nvs-original.bin').read_bytes()
    with (h/'stackchan-factory.bin').open('rb') as f:
        require(f.seek(0,2)==16777216,'flash length')
        f.seek(0x8000)
        require(f.read(32)==struct.pack('<HBBII16sI',0x50aa,1,2,0x9000,16384,b'nvs',0),'NVS partition mismatch')
        f.seek(0x9000);require(f.read(16384)==data,'backups differ')
    inspect(data)
    result=subprocess.run(['ssh','-T','-o','StrictHostKeyChecking=yes','-o','ConnectTimeout=10',args.user+'@'+args.host,'sudo -n cat /etc/stackchan-gateway/device-key'],stdout=subprocess.PIPE)
    require(result.returncode==0,'SSH or sudo failed')
    page=prepare(data,result.stdout.strip(),args.host)
    out=h/'stackchan-candidate'
    require(not out.exists(),'stackchan-candidate already exists; not overwriting')
    out.mkdir(mode=0o700)
    for name,b in [('original-c000.bin',data[-4096:]),('candidate-c000.bin',page)]:
        p=out/name
        with p.open('xb') as f:
            f.write(b);f.flush();os.fsync(f.fileno())
        require(p.read_bytes()==b,'file verification')
    print('OK: original + candidate 4096 bytes each; wifi/ota_url added to candidate only. Device untouched.')

if __name__=='__main__':
    main()
