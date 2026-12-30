org 100h
mov dx,timer
mov ax,251ch
int 21h
mov dx,last
int 27h
timer:
dec byte [cs:ticks]
jnz done
mov byte [cs:ticks],6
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
ticks db 17
pos dw keys
keys dw 1c0dh,011bh,316eh,0
last:
