<#-- The invite (E-79): the person sets a password, then signs in. The
     cell's first person (E-474) learns from it that the cell is ready. -->
<#import "template.ftl" as mail>
<#include "../invite.ftl">
<@mail.emailLayout title=title from=place preview=says>
<@mail.say>${says}</@mail.say>
<@mail.go says=msg("cellSetPassword")/>
<@mail.account/>
<@mail.small>${msg(first?then("cellFactor", "cellFactorMaybe"))}</@mail.small>
<@mail.small>${msg("cellLinkIsYou", linkExpirationFormatter(linkExpiration))}</@mail.small>
</@mail.emailLayout>
