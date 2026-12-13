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

## Read a file

Click a file to open it in the window. An image shows as an image, and a binary file says it is one.

## Edit a file

Click the **Open in a File Pane** button in the viewer's header, and the file opens in a pane of its own, in an editor. Type in the file pane. The file's name gets a dot while the text is not saved. Save with <kbd>⌘</kbd> <kbd>S</kbd>, <kbd>Ctrl</kbd> <kbd>S</kbd>, or the Save button in the pane's header. Hyla writes the text to the host of the file, on this machine or on another.

The text you change stays as you left it while other programs change the file. A save writes your text, and the text it writes is the file's text after that. A save that fails says why. An image and a binary file open read only, as they do in the window.

## Hand a file to a program

Drag a file from the tree into a pane and Hyla types its path there: a shell on this machine gets the path, a pane on another machine gets it [uploaded first](./drops.md).

## What it is not

Not a full code editor: it has no search and no syntax checks. Not a diff: [Changes](./changes.md) shows what an agent changed, file by file.
