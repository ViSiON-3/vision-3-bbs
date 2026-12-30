org 100h
mov dx,timer
mov ax,251ch
int 21h
mov dx,last
int 27h
timer:
dec byte [cs:ticks]
jnz done
%ifdef DOSEMU
mov byte [cs:ticks],10
%elifdef TAP
mov byte [cs:ticks],10
%else
mov byte [cs:ticks],5
%endif
pusha
push ds
push cs
pop ds
mov si,[pos]
lodsw
test ax,ax
jz skip
mov [pos],si
mov cx,ax
mov ah,5
int 16h
skip: pop ds
popa
done: iret
ticks db 55
pos dw keys
%ifdef TAP
keys dw 3920h
%else
keys dw 1f73h,1579h,1f73h,186fh,1970h,1c0dh,1579h,1265h,1579h,0b30h,1c0dh,1071h
%ifdef DOSEMU
times 120 dw 3920h
%else
times 24 dw 3920h
%endif
%endif
dw 0
last:
