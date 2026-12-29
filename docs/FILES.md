# The file manager

**Data → Storage → File manager** browses the folders this server is set up
with, on every drive, while the server is awake: upload, download, make
folders, rename, copy, move, delete and set permissions. It is off until you turn
it on, because the work is done as root.

## Turning it on

Name `files` when `cirrusux-setup init` asks about optional pages, or switch
it on in the panel's setup. Later: add `files` to `CIRRUS_FEATURES` in the
server's `host.env` and run `sudo cirrusux-setup apply`. By hand, in
`helper.env`:

```sh
FILES=yes     # or read: browse and download only
```

and the `CIRRUS_FILES` rules from `deploy/server/sudoers-cirrusux` in
`/etc/sudoers.d/cirrusux`. Leave those rules out to rule it out altogether.

## What it reaches

Only the folders root's own config names: `MEDIA_ROOTS` and
`STORAGE_ROOTS`, which can be changed, and the apps, backups and archive
folders, which can be looked at and nothing more: their files can't be
downloaded either. The backups folder shows once the first backup has made
it.

### To add a drive

CirrusUX doesn't partition, format or mount disks: do that on the server
first. A disk that nothing uses is listed under **Disk health** on the
Storage page ("1 disk is not in use: sdb, 4 TB"), when the `disks` module
is on.

1. Format the disk and mount it, with a line in `/etc/fstab` so it is there
   after a restart. Formatting erases the disk, so check its name with
   `lsblk` first:

   ```sh
   sudo mkfs.ext4 -L bigdisk /dev/sdb
   sudo mkdir -p /mnt/bigdisk
   echo 'LABEL=bigdisk /mnt/bigdisk ext4 defaults,nofail 0 2' | sudo tee -a /etc/fstab
   sudo mount /mnt/bigdisk
   ```

2. Add its folder to `STORAGE_ROOTS` in `/etc/cirrusux/helper.env` on the
   server (not `host.env`). Folders are separated by spaces:

   ```sh
   STORAGE_ROOTS="/mnt/bigdisk"
   ```

3. Nothing has to be restarted. The folder is in the file manager at once.
   Press **Measure now** on the Storage page to see it there too.

The helper decides this on the server, whatever the panel asks for:

- System folders and CirrusUX's own folders are never opened.
- Hidden files and folders (names starting with a dot) are listed, greyed
  and locked: never opened, downloaded or changed. A new name can't start
  with a dot.
- Links are never followed, so one planted in a shared folder can't lead
  anywhere else.
- Nothing is overwritten. If a name is taken, the action stops and says so.
- Permissions are the plain owner, group and everyone ones. The special
  bits (setuid, setgid, sticky) are shown, as in `rwxrwsr-x`, and can't be
  set. A folder keeps the ones it has when its permissions change, such as
  the shared group of an app's media folder. A program loses them.

## Over SFTP

**File transfer** lists what each of the server's own accounts gets to, in
**Folder access**. That comes from the server's file permissions, not from
the panel: an account writes where it, or a group it is in, may write.

The account that ran `cirrusux-setup init` with `sudo` may add files to
`/srv/media`: setup puts it in the apps' group (`cirrusux-apps`) and lets
that group write there. For another account, add its name to
`APPS_MEDIA_USERS` in `host.env` and run `sudo cirrusux-setup apply apps`;
it counts from the account's next login. A server set up before this has
no account there until you name one.

Inside `/srv/media`, a folder an app made belongs to the app. To add files
to it over SFTP, use the file manager's permissions to let the group
write, or upload with the panel.

## Looking and listening

Press a picture, a film or a song to open it in the page; the arrows go to
the next one in the folder. Nothing is copied or converted on the way, so it
plays if your browser knows that kind of file. MP4, WebM, MP3 and FLAC play
in most browsers. Many MKV films, HEVC video and HEIC photos don't: download
those, or use a media app such as Jellyfin. Any other file, such as a text
or a PDF, isn't shown in the page: Enter or a double click offers
**Download**.

- **Thumbnails** of JPEG, PNG and GIF pictures are made by the agent, which
  isn't root. Small WebP, AVIF, BMP and SVG pictures are shown as they are.
  Your browser takes the ones of films itself, in **Grid** only, which reads
  a few MB of each film.
- Your browser keeps picture thumbnails for up to 30 days.
- Activity gets one entry an hour for a file you open, and one for the
  thumbnails of a folder.
- Something that plays keeps the server awake. Something paused doesn't.

## Copy and move

Select with a click, Ctrl or Shift, then **Copy** or **Cut**, open another
folder and **Paste**. **Copy to…** and **Move to…** do it in one step, on any
drive. A right click has the same choices.

| Key | Does |
| --- | --- |
| Ctrl+C, Ctrl+X, Ctrl+V | Copy, cut, paste (⌘ on a Mac) |
| F2 | Rename |
| Delete | Delete, after asking |
| Ctrl+A, Esc | Select all, select nothing |
| Enter, arrows | Open, go to the next one |

- Pastes, moves and renames happen at once. The message that says so has an
  **Undo**, and so does Activity.
- Nothing is overwritten. If a name is taken you are asked, for an upload
  too: **Keep both** adds a number, such as `film (2).mkv`, and **Skip**
  leaves it out. A copy in the same folder always gets a number.
- A copy keeps the owner, permissions and date, so nobody can read it who
  couldn't read the original. Links are copied as links, never followed,
  with their owner. Pipes, devices and other special files are left out, and
  the message says how many.
- A move within a disk is instant. To another disk, everything is copied
  first and only then is the original deleted, for good and without an Undo:
  move it back instead. A file that changed meanwhile stays in the old place
  too, and the panel says so.
- Keep the tab open until it is done. Closing it, or **Stop**, ends the copy
  and removes what wasn't finished. If the agent or the server itself stops
  in the middle, the unfinished copy stays as a hidden
  `.cirrusux-upload-…` file, which you can delete.

## The sidebar

It shows the selection, or the open folder, in three tabs: **Details** (a
preview, type, size, dates, owner and full path), **Permissions** and
**History** (its recent transfers and changes). The button at the top right
hides it; the panel remembers that. On a phone or tablet the
same button opens it over the files.

## Folder sizes

Sizes are counted each time a folder is opened, for at most 30 seconds. If
that isn't enough, a size reads "over 1.2 TB", and pressing Refresh usually
gets further. Hidden files count. A file with several names (hard links)
counts once, and the folder of deleted files isn't included.

## Deleting

Deleting moves the file to a folder on the same disk that only root can
read (`.cirrusux-deleted`). **Undo** on the message, Activity or **Deleted
files** puts it back. If its name was taken meanwhile, **Restore** asks:
**Keep both** puts it back with a number, such as `note (2).txt`.

It still takes up space there. **Delete for good…** asks you to type the
name, and **Empty…** deletes everything listed for good after you type
`empty`. Nothing empties it by itself.

## Limits

- One upload may be up to 64 GB. A folder can't be downloaded in one go.
- A folder shows at most 500 things at once, and fewer when their names are
  very long. The page says so under the list. The server sorts before it
  leaves any out, so sorting by size or date shows the largest or newest of
  the whole folder, and search looks through all of it. **Select all** takes
  only what is shown.
- A file whose name has a line break or another character that can't be
  typed is listed and locked. Rename it on the server.
- A copy needs room for all of it, with 256 MB to spare.
- Deleting and permission changes are confirmed first. Every change is
  written to Activity.
