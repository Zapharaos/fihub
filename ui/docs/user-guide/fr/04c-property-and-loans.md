# 4 ter. Immobilier et prêts (`/dashboard/property`)

Ajoutez vos biens immobiliers et vos prêts pour voir votre **valeur nette** sur le [tableau de bord](03-dashboard.md) : la valeur de vos comptes, plus vos biens, moins ce qu'il reste à rembourser.

L'immobilier et les prêts ne comptent que dans la valeur nette. La valeur de marché, la performance (TWR, XIRR), l'analyse, la répartition, les récapitulatifs et la fiscalité n'en tiennent pas compte.

## Biens immobiliers

- **Date et prix d'achat** : le bien compte à partir de ce jour, à ce prix.
- **Frais d'achat** (notaire, agence) : pour information, ils ne font pas partie de la valeur.
- **Estimations** : quand la valeur change, ajoutez une estimation avec sa date. Elle s'applique jusqu'à la suivante ; la valeur ne bouge pas entre les deux.
- **Votre quote-part** : saisissez les montants entiers, et 50 si vous possédez la moitié du bien. Seule votre part est comptée.
- **Date de vente** : le bien ne vaut plus rien à partir de ce jour, et l'historique est conservé. Supprimer le bien le retire aussi du passé.

## Prêts

- Saisissez le montant emprunté, le taux annuel hors assurance, la date de début et la durée en mois. La première mensualité tombe un mois après la date de début.
- **Mensualité** : calculée si vous la laissez vide. Renseignez-la si celle de votre banque diffère, par exemple à cause des arrondis. Une mensualité égale aux intérêts signifie que tout le capital est remboursé à la fin (prêt in fine).
- **Assurance** : pour information, elle ne fait pas partie de la dette.
- **Bien financé** : facultatif. Le prêt est alors déduit de la valeur nette de ce bien, et reprend sa quote-part à la création.
- **Date de remboursement anticipé (total)** : plus rien n'est dû à partir de ce jour.
- **Modifications** : un remboursement anticipé partiel, un taux renégocié ou une nouvelle mensualité, chacun avec sa date. L'historique avant cette date ne change pas. Sans nouvelle mensualité, choisissez ce qui reste identique : la date de fin (la mensualité est recalculée) ou la mensualité (le prêt se termine plus tôt, ou plus tard si le taux monte). Un prêt in fine le reste, avec sa date de fin.

Une modification faite entre deux mensualités compte pour le mois entier : le capital restant dû peut différer de celui de votre banque de quelques jours d'intérêts. Les pénalités de remboursement anticipé ne font pas partie de la dette.

Les mensualités ne sont pas déduites de vos comptes : elles viennent de vos transactions bancaires. Les loyers et les charges se suivent sur la page [Trésorerie](/dashboard/cash-flow).

> **Ne comptez pas un prêt deux fois.** Certaines banques transmettent le prêt comme un compte au solde négatif via les [connexions bancaires](04b-bank-connections.md). S'il figure déjà dans vos comptes, ne l'ajoutez pas ici, ou supprimez ce compte.

## Bon à savoir

- Les montants dans une autre devise sont convertis au taux de chaque jour. Avant le premier taux connu, c'est ce premier taux qui est utilisé.
- L'immobilier et les prêts font partie de la sauvegarde de **Profil > Données**. Quand vous la restaurez, ceux que vous avez déjà (même nom et même date) sont conservés tels quels.
