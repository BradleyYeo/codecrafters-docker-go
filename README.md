# Fundamentals of Containers and Software Design

This repository is more than just a Go implementation of Docker; it is a profound exercise in applied software design. 

As an engineer mastering Linux systems, Containers, and Kubernetes, your objective is not merely to write code that works, but to build durable mental models. This guide will walk you through rebuilding this project from scratch, anchored firmly in fundamental principles.

---

## Part 1: The Core Mental Model (First Principles)

What is a container? 

*A container does not exist.*

Unlike a Virtual Machine, which uses a hypervisor to simulate physical hardware, a container is merely a lie told to a process by the Linux Kernel. A container is a user-space concept glued together using three core Linux primitives:

1. **Namespaces (`Cloneflags`)**: Restricts what a process can *see* (e.g. "You are PID 1, and no other processes exist!").
2. **Chroot / Cgroups**: Restricts what a process can *use* (e.g. "This directory is your entire hard drive", "You only get 10MB of RAM").
3. **Capabilities**: Restricts what a process can *do* (e.g. "You cannot mount file systems").

When writing a container runtime from scratch, your goal is to orchestrate these kernel primitives before executing the target binary.

---

## Part 2: Software Design Philosophy

When we built this implementation, we explicitly chose a modular layout (`container.go`, `fs.go`, `registry.go`). Why? Let's consult the experts.

### 1. Concept Design (Daniel Jackson)
Jackson argues that software is defined by its *Concepts*—independent, operational entities. 
If we put all our code in `main.go`, we blur the lines between "Downloading a File" and "Isolating a Process". 
* **The "Container" Concept**: Represents the configuration and the execution (`cmd.Run()`).
* **The "Registry" Concept**: Represents authentication and HTTP blob fetching.
* **The "Filesystem" Concept**: Represents directory manipulation and `chroot` prep.

**Why it matters:** If Docker releases a v3 API, you only change the Registry Concept. The Execution Concept fundamentally does not care how the bits arrived on disk. 

### 2. Deep Modules (John Ousterhout)
Ousterhout states that the best modules are "Deep"—they have extremely simple interfaces but hide massive complexity.
Look at our `fs.go`:
```go
func setupRootFS(image, src string) (string, error)
```
The caller provides two strings. Internally, this module fetches auth tokens, mitigates executable collisions, mounts dummy directories (`/dev/null`), and manipulates permissions. The caller is blissfully unaware. This severely reduces cognitive load.

### 3. State and Failure Boundaries (Jimmy Koppel)
Koppel emphasizes that implicit state (like `panic()`) destroys maintainability. By explicitly returning `error` from our deeply nested I/O functions and only calling `os.Exit(1)` inside `main.go`, we push failure handling to the architectural boundary.

> **Where Experts Disagree:**
> * **Package Structure in Go**: Many Go purists argue for flat structures for small projects (monolithic `main.go`) to avoid premature abstraction. However, the counter-argument (which we subscribe to here) is that physical file separation without sub-packaging provides the clearest mental boundaries without the overhead of cyclical import management.
> * **Panics vs Errors**: Some developers use `panic` for "impossible" conditions like failing to create a temp directory. Software design experts fiercely disagree, arguing that in a library or imported module, *nothing* is impossible, and stealing control flow from the parent execution environment is an anti-pattern.

---

## Part 3: Rebuilding From Scratch (Step-by-Step)

If you were to delete this repository and start over, here is the mental progression you must follow:

### Step 1: The Execution Boundary (`container.go`)
1. Create a `Container` struct.
2. Use Go's `os/exec` to define a command.
3. Attach `syscall.SysProcAttr` to the command.
4. Set `Cloneflags` to `syscall.CLONE_NEWPID | syscall.CLONE_NEWNS`. **Understand that this is where the magic happens. You are telling the Linux Kernel to segregate this process tree.**

### Step 2: The Filesystem Illusion (`fs.go`)
You cannot `chroot` into thin air.
1. Create a temporary directory.
2. If the user passes a command like `/bin/echo` that relies on host architecture, be incredibly careful not to copy incompatible host binaries into an Alpine container (glibc vs musl libc).
3. Create required pseudo-directories like `/dev/null` manually, because the new namespace will have absolutely nothing.

### Step 3: The World Outside (`registry.go`)
1. Understand the Registry API flow: **Auth Token** -> **Manifest** -> **Blobs (Layers)**.
2. Note that Docker returns an OCI Index first. You must parse this index to find the architecture you need (`linux/amd64`) before fetching the actual manifest layer.
3. Fetch the blobs as `.tar.gz` and shell out to `tar` to unpack them into the temporary directory created in Step 2.

### Step 4: Wire it together (`main.go`)
1. Extract arguments (`os.Args`).
2. Call `setupRootFS` (which calls `pullImage`).
3. Instantiate the `Container`.
4. Call `.Run()`.
5. Capture the *internal* exit code of the `exec.ExitError` and map it identically to the *external* exit code using `os.Exit()`.

---

## Part 4: Active Recall Queries (For your Obsidian Notes)

Integrate these questions into your study schedule (0930-1130 / 1500-1730):

1. **Q:** What specific syscall flag isolates process creation, and how does it trick `getpid()`?
2. **Q:** Describe the architectural difference between John Ousterhout's "Deep Modules" and an alternative "Shallow Module".
3. **Q:** Why must you resolve an OCI Index before downloading an image manifest from Docker Hub?
4. **Q:** How did we avoid dynamic linking collisions when mimicking Codecrafters' `docker-explorer` setup?
