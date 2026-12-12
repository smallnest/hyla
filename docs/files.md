---
title: Files
description: Browse a session's folder in the side panel, edit a file without leaving Hyla, and hand its path to a program.
---

# Files

The side panel has a **Files** view of the folder a session works in, so you can look at a file without leaving the window.

![Hyla's window with the Files panel open on the session's folder](./images/files-window-en.jpg)

*The Files view in the side panel, on the folder of the selected session.*

## Open it

Choose **View › Toggle Files** (<kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>F</kbd>), or press the Files button in the side panel. The tree follows the selected session: a project's folder, the home folder for a session that started there, or a folder on [another machine](./remote.md).

![The Files tree: folders unfold in place, and a file carries an icon by its type](./images/files-panel-en.jpg)

*Folders unfold where they are; a file shows its type before you open it.*

## Edit a file

Click a file to open it in the window. A text file opens in an editor. Type in it to change it. Press <kbd>⌘</kbd> <kbd>S</kbd>, or the Save button, to write the change to the host. A dot after the file name shows unsaved changes. Hyla does not replace your unsaved text when the file changes on disk.

An image shows as an image. A binary file says it is one. Both are read only.

## Hand a file to a program

Drag a file from the tree into a pane and Hyla types its path there: a shell on this machine gets the path, a pane on another machine gets it [uploaded first](./drops.md).

## What it is not

Not a full code editor, and not a diff: [Changes](./changes.md) shows what an agent changed, file by file.
