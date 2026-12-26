# The file manager

**Data → Storage → File manager** browses the folders this server is set up
with, on every drive, while the server is awake: upload, download, make
folders, rename, move, delete and set permissions. It is off until you turn
it on, because the work is done as root.

## Turning it on

Add `files` to `CIRRUS_FEATURES` in the server's `host.env` and run
`sudo cirrusux-setup apply`. By hand, in `helper.env`:

```sh
FILES=yes     # or read: browse and download only
```

and the `CIRRUS_FILES` rules from `deploy/server/sudoers-cirrusux` in
`/etc/sudoers.d/cirrusux`. Leave those rules out to rule it out altogether.

## What it reaches

Only the folders root's own config names: `MEDIA_ROOTS` and
`STORAGE_ROOTS`, which can be changed, and the apps, backups and archive
folders, which can be looked at and nothing more. To add a drive, add its
folder to `STORAGE_ROOTS`.

The helper decides this on the server, whatever the panel asks for:

- System folders, hidden files (names starting with a dot) and CirrusUX's
  own folders are never opened.
- Links are never followed, so one planted in a shared folder can't lead
  anywhere else.
- Nothing is overwritten. If a name is taken, the action stops and says so.
- Permissions are the plain owner, group and everyone ones. The special
  bits (setuid, setgid, sticky) can't be set.

## Looking and listening

Press a picture, a film or a song to open it in the page; the arrows go to
the next one in the folder. Nothing is copied or converted on the way, so it
plays if your browser knows that kind of file. MP4, WebM, MP3 and FLAC play
in most browsers. Many MKV films, HEVC video and HEIC photos don't: download
those, or use a media app such as Jellyfin.

- **Thumbnails** of JPEG, PNG and GIF pictures are made by the agent, which
  isn't root. Small WebP, AVIF, BMP and SVG pictures are shown as they are.
  Your browser takes the ones of films itself, in **Grid** only, which reads
  a few MB of each film.
- Your browser keeps picture thumbnails for up to 30 days.
- Activity gets one entry an hour for a file you open, and one for the
  thumbnails of a folder.
- Something that plays keeps the server awake. Something paused doesn't.

## Folder sizes

Sizes are counted each time a folder is opened, for at most 30 seconds. If
that isn't enough, a size reads "over 1.2 TB", and pressing Refresh usually
gets further. Hidden files count. A file with several names (hard links)
counts once, and the folder of deleted files isn't included.

## Deleting

Deleting moves the file to a folder on the same disk that only root can
read (`.cirrusux-deleted`), and **Undo** or **Deleted files** puts it back.
It still takes up space there. Deleting for good asks you to type the name.
Nothing empties it by itself.

## Limits

- One upload may be up to 64 GB. A folder can't be downloaded in one go.
- Files can't be moved from one disk to another yet: the panel says so
  and changes nothing.
- Every change is confirmed and written to Activity.
