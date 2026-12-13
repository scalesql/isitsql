@ECHO OFF
if "%~1"=="-FIXED_CTRL_C" (
   REM Remove the -FIXED_CTRL_C parameter
   SHIFT
) ELSE (
   REM Run the batch with <NUL and -FIXED_CTRL_C
   CALL <NUL %0 -FIXED_CTRL_C %*
   GOTO :EOF
)

REM Collect the remaining arguments (SHIFT doesn't change %*), e.g. -race
SET RUN_ARGS=
:collect
if "%~1"=="" GOTO run
SET RUN_ARGS=%RUN_ARGS% %1
SHIFT
GOTO collect

:run
PowerShell -File run.ps1 %RUN_ARGS%


