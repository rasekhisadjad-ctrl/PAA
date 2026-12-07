Set shell = CreateObject("WScript.Shell")
Set fs = CreateObject("Scripting.FileSystemObject")
program = fs.BuildPath(fs.GetParentFolderName(WScript.ScriptFullName), "ProductAnalysisAgent.exe")
shell.Run Chr(34) & program & Chr(34), 0, False
