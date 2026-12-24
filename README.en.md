# osu!Collector Downloader

[한국어](README.md) | **English**

Found a collection you like on osu!Collector? Copy its link to download all the beatmaps at once and open them in osu!.

## Download your first collection

On Windows, open the `bin` folder and double-click **osu-collector-downloader-gui.exe**. You don’t need to install Go or Python.

1. Open the collection on osu!Collector and copy the link from your browser’s address bar.
2. Paste the link into the app. If you know the collection ID, you can enter just the number, such as `44`.
3. Choose where to save your files under **Download folder**. **Download mirror** lets you choose which server to download from. You can leave it at the default.
4. If **Skip installed** is on, make sure the selected `Songs` folder belongs to your osu!stable installation. If you only use osu!lazer, turn this option off.
5. Click **Load collection** and review the list. Click a **Set ID** to open its osu! beatmap set page in your default browser. To open the beatmaps automatically after downloading, turn on **Open in osu! when done**.
6. Click **Download all**. To open a beatmap later, click **Open folder** and double-click its `.osz` file.

> **Searching only changes what you see.** Even if your search shows just one song, **Download all** downloads every beatmap set in the queue.

## Choose what to download

- **Skip installed** checks your osu!stable `Songs` folder. A beatmap set can include several difficulties for the same song. If you’re missing any difficulty the collection calls for, the app downloads the whole set. It can’t check beatmaps installed in osu!lazer.
- **No video** saves each set without background videos as a `.no-video.osz` file. If the original `.osz` file is already in the same folder, the app keeps it intact.

If you only want the collection list, stop after clicking **Load collection**. The app saves the full list as a `.json` file in your download folder. To play a beatmap, open its `.osz` file.

## Resume a download or retry failed sets

Click **Stop** to pause the download, then **Resume** when you’re ready to continue. You can also click **Resume** to retry failed sets.

If you’ve closed the app, reopen it, select the same download folder, load the same collection, and click **Download all**. The app checks existing files and skips complete, valid sets. Any set that was only partly downloaded starts over.

## Frequently asked questions

### What does “Next request in” mean?

The countdown shows how long the app needs to wait before asking the server for another file. Downloads continue automatically. The estimate next to the progress bar shows how much time is left for the entire queue. At first, you may see **Estimating time left…**.

### Where can I find my Songs folder?

Paste `%LOCALAPPDATA%\osu!\Songs` into the address bar in Windows File Explorer and press Enter. If you installed osu!stable elsewhere, look for `Songs` inside that installation folder. You can also turn off **Skip installed** to download without checking your library.

### Why won’t the app window open?

Check that the filename ends in `-gui.exe`. The app needs the Microsoft Edge WebView2 Runtime to display its window. If it’s missing, install it from [Microsoft’s WebView2 download page](https://developer.microsoft.com/microsoft-edge/webview2/) and open the app again.
