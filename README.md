# Task Manager Derby

Your open programs, but they're horses. Whoever works your PC hardest wins.

Nobody asked for this. It's free.

## Get it

Download `TaskManagerDerby.exe` from [Releases](../../releases) and run it. There is nothing to install.

It needs Windows 10 or 11 and Microsoft Edge WebView2, which is normally already there.

The program isn't signed, so Windows may show a blue "Windows protected your PC" box the first time. The checksum on the release page lets you check that your download is the same file.

## How to play

1. Look at the line-up. Click a horse to choose who runs.
2. Press **Start the race**.
3. Regret having so many tabs open.

A horse runs as fast as its program uses the processor. A program that uses more memory is a rounder horse.

## Privacy

The Derby reads the names of your running programs, how much processor time and memory they use, and whether they have a window. It never reads window titles or documents.

Nothing leaves your computer: the race window is blocked from the internet. Its working files are deleted when you close it.

## Build it yourself

You need [Go](https://go.dev/dl/) 1.26 or newer, on Windows.

```
go build -trimpath -ldflags "-s -w -H windowsgui" -o TaskManagerDerby.exe .
```

The commentator's recordings aren't part of the source, so a copy you build yourself has captions but no commentator.

## Licence

The code is under the [MIT licence](LICENSE). The commentator is an AI voice made with ElevenLabs; his recordings are in the released program only and are not covered by the MIT licence. The open source parts it is built with are listed in [THIRD_PARTY_LICENSES.txt](THIRD_PARTY_LICENSES.txt).

This is a joke, made by fans of a good horse. It is not connected to Microsoft or to any program that enters the race.
