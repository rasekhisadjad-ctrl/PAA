# Research

The workspace backup button was calling the shared report-style dialog even though its following POST never used the selected style. The separate document export action passes the selected style on its actual analysis export request.
