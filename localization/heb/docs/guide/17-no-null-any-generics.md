<!-- source: docs/guide/17-no-null-any-generics.md @ 362a461 -->

<div dir="rtl">

> זהו תרגום של [המקור באנגלית](../../../../docs/guide/17-no-null-any-generics.md). במקרה של הבדל, הגרסה האנגלית היא הקובעת.

# 17. ערכי null מטופסים, טיפוסים קונקרטיים וגנריקה

לכל טיפוס ערך יש ערך null משלו. כתבו `int.null`,‏ `string.null`, או
`Array<int>.null` כדי לייצג ערך חסר. המאפיין הבוליאני לקריאה בלבד
`value.isNull` בודק אם הערך חסר. משתנה שמוצהר כ־`int n;` מתחיל
ב־`int.null`. אפס, false, מחרוזת ריקה ומערך ריק הם ערכים קיימים.

</div>

```actionscript
package main;

protected int main() {
    int count;
    trace(count.isNull);        // true
    count = 0;
    trace(count.isNull, count); // false 0
    count = int.null;
    trace(count.isNull);        // true
    return 0;
}
```

<div dir="rtl">

כשמעדכנים קוד ישן, כתבו במפורש את הערך ההתחלתי של מונים ומערכים.
השתמשו ב־`int count = 0;` או ב־`Array<int> items = [];` כדי להתחיל
מאפס או ממערך ריק.

פונקציה יכולה להחזיר null מטופס אם החיפוש לא מצא התאמה. כאן האינדקס
של ההתאמה הראשונה הוא אפס, ולכן יש תוצאה.

</div>

```actionscript
package main;

public int find(Array<string> names, string wanted) {
    for (int i = 0; i < names.length; i++) {
        if (names[i] == wanted) {
            return i;
        }
    }
    return int.null;
}

protected int main() {
    Array<string> names = ["Ada", "Grace"];
    int index = find(names, "Ada");
    if (!index.isNull) {
        trace(names[index]); // Ada
    }
    trace(find(names, "Lin").isNull); // true
    return 0;
}
```

<div dir="rtl">

פעולות חשבון, גישה לפי אינדקס וקריאה לערך פונקציה זקוקות לערך
קונקרטי. אם האופרנד הוא null, הפעולה זורקת `TypeError`
(`ASX-RUN-013`) שאפשר לתפוס. השמה, העברת ארגומנט לפונקציית RuneScript
והחזרת ערך משמרות את ה־null ואת הטיפוס המוצהר. כללי הטיפוסים של
אופרטורים כמו `==` נשארים בתוקף.

לכל משתנה, פרמטר ותוצאה יש טיפוס קונקרטי. `null` לבדו הוא שם שלא
הוגדר, ו־`any` הוא טיפוס לא מוכר. כתבו פונקציות לטיפוסים הדרושים.
הטיפוסים המובנים `Array<T>` ו־`Signal<T>` מקבלים ארגומנט טיפוס.

הבא: [מספרים לעומק](18-numbers.md)

</div>
