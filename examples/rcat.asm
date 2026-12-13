; Handwritten NASM implementation of examples/rcat.rsc for Linux x86-64
; and GNU libc. Assemble with nasm -f elf64 and link with cc.
bits 64
default rel
global main
extern open, read, write, close, signal, dprintf, __errno_location, strerror

%define EINTR 4
%define EISDIR 21
%define SIGPIPE 13
%define SIG_IGN 1
%define BUFFER_SIZE 65536

section .rodata
usage_error: db "rcat: invalid option: %s", 10
             db "usage: rcat [-u] [--] [file ...]", 10, 0
input_error: db "rcat: io.stream.read: cannot read standard input", 10, 0
output_error: db "rcat: io.stream.write: cannot write standard output", 10, 0
opening: db "rcat: io.stream.open: cannot open %s: %c%s", 10, 0
reading: db "rcat: io.stream.read: cannot read %s: %c%s", 10, 0
closing: db "rcat: io.stream.close: cannot close %s: %c%s", 10, 0

section .bss
align 64
buffer: resb BUFFER_SIZE

section .text
main:
    push rbp
    mov rbp, rsp
    push rbx
    push r12
    push r13
    push r14
    push r15
    sub rsp, 8
    mov r12d, edi                   ; argc
    mov r13, rsi                    ; argv
    mov ebx, 1                      ; first argument after the executable
    xor r14d, r14d                  ; exit status
    mov edi, SIGPIPE
    mov esi, SIG_IGN                ; write returns EPIPE
    call signal wrt ..plt
.options:
    cmp ebx, r12d
    jge .default_input
    mov rax, [r13+rbx*8]
    cmp byte [rax], '-'
    jne .operand
    cmp byte [rax+1], 0
    je .operand
    cmp word [rax+1], '-'
    je .end_options
    cmp word [rax+1], 'u'
    jne .bad_option
    inc ebx
    jmp .options
.end_options:
    inc ebx
    cmp ebx, r12d
    jl .operand
.default_input:
    xor edi, edi
    call copy_fd
    test eax, eax
    jz .done
    cmp eax, 1
    je .input_error
    jmp .output_error
.bad_option:
    mov rdx, rax
    lea rsi, [usage_error]
    jmp .fail
.operand:
    mov r15, [r13+rbx*8]
    cmp byte [r15], '-'
    jne .open
    cmp byte [r15+1], 0
    jne .open
    xor edi, edi
    call copy_fd
    cmp eax, 2
    je .output_error
    test eax, eax
    jz .next
    mov r14d, 1
    lea rsi, [input_error]
    call print_line
    jmp .next
.open:
    mov rdi, r15
    xor esi, esi                    ; O_RDONLY
    xor eax, eax                    ; open is variadic
    call open wrt ..plt
    test eax, eax
    jns .copy_file
    call __errno_location wrt ..plt
    cmp dword [rax], EINTR
    je .open
    mov edx, [rax]
    lea rsi, [opening]
    call .file_error
    jmp .next
.copy_file:
    mov [rbp-48], eax
    mov edi, eax
    call copy_fd
    cmp eax, 2
    je .close_after_output_error
    test eax, eax
    jz .close
    call __errno_location wrt ..plt
    mov edx, [rax]
    lea rsi, [reading]
    cmp edx, EISDIR                 ; report directories as open failures
    jne .file_read_error
    lea rsi, [opening]
.file_read_error:
    call .file_error
.close:
    mov edi, [rbp-48]
    call close wrt ..plt
    test eax, eax
    jz .next
    ; Linux has already released the descriptor even on EINTR.
    call __errno_location wrt ..plt
    mov edx, [rax]
    lea rsi, [closing]
    call .file_error
.next:
    inc ebx
    cmp ebx, r12d
    jl .operand
    jmp .done
.close_after_output_error:
    mov edi, [rbp-48]
    call close wrt ..plt
    test eax, eax
    jz .output_error
    call __errno_location wrt ..plt
    mov edx, [rax]
    lea rsi, [closing]
    call .file_error
.output_error:
    lea rsi, [output_error]
    jmp .fail
.input_error:
    lea rsi, [input_error]
.fail:
    mov r14d, 1
    call print_line
.done:
    mov eax, r14d
    add rsp, 8
    pop r15
    pop r14
    pop r13
    pop r12
    pop rbx
    pop rbp
    ret

; Report a file failure. RSI is the format, R15 the path, EDX errno.
.file_error:
    push rsi
    mov edi, edx
    call strerror wrt ..plt
    pop rsi
    movzx ecx, byte [rax]
    or ecx, 32                      ; libc's English error starts uppercase
    lea r8, [rax+1]
    mov rdx, r15
    mov r14d, 1
    jmp print_line

print_line:
    mov edi, 2
    xor eax, eax
    jmp dprintf wrt ..plt

; EDI is the input descriptor. Return 0 on EOF, 1 on read failure (errno
; is preserved), or 2 on write failure. A short write resumes mid-buffer.
copy_fd:
    push rbx
    push r12
    push r13
    mov ebx, edi
.read:
    mov edi, ebx
    lea rsi, [buffer]
    mov edx, BUFFER_SIZE
    call read wrt ..plt
    test rax, rax
    jz .return
    js .read_error
    lea r12, [buffer]
    mov r13, rax
.write:
    mov edi, 1
    mov rsi, r12
    mov rdx, r13
    call write wrt ..plt
    test rax, rax
    js .write_error
    jz .write_failed
    add r12, rax
    sub r13, rax
    jnz .write
    jmp .read
.read_error:
    call __errno_location wrt ..plt
    cmp dword [rax], EINTR
    je .read
    mov eax, 1
    jmp .return
.write_error:
    call __errno_location wrt ..plt
    cmp dword [rax], EINTR
    je .write
.write_failed:
    mov eax, 2
.return:
    pop r13
    pop r12
    pop rbx
    ret

section .note.GNU-stack noalloc noexec nowrite progbits
